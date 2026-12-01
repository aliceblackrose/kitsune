// Package command implements a platform-independent, Brigadier-inspired command kernel.
package command

import (
 "context"
 "errors"
 "fmt"
 "regexp"
 "sort"
 "strconv"
 "strings"
 "sync"
 "sync/atomic"
)

type Kind uint8
const (
 String Kind = iota + 1
 Integer
 Boolean
)

var (
 ErrNotFound = errors.New("unknown command")
 ErrDenied = errors.New("permission denied")
 ErrInvalid = errors.New("invalid arguments")
 namePattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
)

type Argument struct {
 Name, Description string
 Kind Kind
 // Suggest supplies string autocomplete candidates. It must not mutate shared state.
 Suggest func(context.Context, Invocation, string) []string
}

type Invocation struct {
 Path string
 UserID, GuildID, ChannelID string
 Permissions uint64
 Values map[string]any
}

type Handler func(context.Context, Invocation) (string, error)
type Middleware func(Handler) Handler

type Definition struct {
 Path, Description string
 Arguments []Argument
 RequiredPermissions uint64
 Middleware []Middleware
 Run Handler
}

// Module describes a contribution. Dependencies must already be installed.
// The kernel owns copies of metadata, but callbacks remain the module's responsibility.
type Module struct {
 ID string
 Dependencies []string
 Commands []Definition
 Middleware []Middleware
}

type node struct {
 children map[string]*node
 command *Definition
}

type snapshot struct {
 root *node
 definitions []Definition
 handlers map[string]Handler
}

type Kernel struct {
 mu sync.Mutex
 modules map[string]Module
 active atomic.Pointer[snapshot]
}

func New() *Kernel {
 k := &Kernel{modules: make(map[string]Module)}
 s, _ := compile(k.modules)
 k.active.Store(s)
 return k
}

func cloneDefinition(d Definition) Definition {
 d.Arguments = append([]Argument(nil), d.Arguments...)
 d.Middleware = append([]Middleware(nil), d.Middleware...)
 return d
}

func cloneModule(m Module) Module {
 m.Dependencies = append([]string(nil), m.Dependencies...)
 m.Middleware = append([]Middleware(nil), m.Middleware...)
 defs := make([]Definition, len(m.Commands))
 for i, d := range m.Commands { defs[i] = cloneDefinition(d) }
 m.Commands = defs
 return m
}

func copyModules(mods map[string]Module) map[string]Module {
 result := make(map[string]Module, len(mods))
 for id, m := range mods { result[id] = m }
 return result
}

// Install adds a module atomically. A failed compile leaves the old snapshot active.
func (k *Kernel) Install(m Module) error {
 k.mu.Lock()
 defer k.mu.Unlock()
 if _, ok := k.modules[m.ID]; ok { return fmt.Errorf("module %q already installed", m.ID) }
 next := copyModules(k.modules)
 next[m.ID] = cloneModule(m)
 return k.publish(next)
}

// Replace recompiles a module without disturbing in-flight invocations.
func (k *Kernel) Replace(m Module) error {
 k.mu.Lock()
 defer k.mu.Unlock()
 if _, ok := k.modules[m.ID]; !ok { return fmt.Errorf("module %q not installed", m.ID) }
 next := copyModules(k.modules)
 next[m.ID] = cloneModule(m)
 return k.publish(next)
}

// Uninstall fails if another installed module requires the removed module.
func (k *Kernel) Uninstall(id string) error {
 k.mu.Lock()
 defer k.mu.Unlock()
 if _, ok := k.modules[id]; !ok { return fmt.Errorf("module %q not installed", id) }
 next := copyModules(k.modules)
 delete(next, id)
 return k.publish(next)
}

func (k *Kernel) publish(next map[string]Module) error {
 s, err := compile(next)
 if err != nil { return err }
 k.modules = next
 k.active.Store(s)
 return nil
}

func compile(mods map[string]Module) (*snapshot, error) {
 s := &snapshot{root: &node{children: map[string]*node{}}, handlers: map[string]Handler{}}
 ids := make([]string, 0, len(mods))
 for id := range mods { ids = append(ids, id) }
 sort.Strings(ids)
 // Dependency-first deterministic ordering, including middleware ordering.
 marks := map[string]int{}
 var ordered []Module
 var visit func(string) error
 visit = func(id string) error {
  if marks[id] == 2 { return nil }
  if marks[id] == 1 { return fmt.Errorf("dependency cycle at %q", id) }
  m, ok := mods[id]
  if !ok { return fmt.Errorf("missing dependency %q", id) }
  if !namePattern.MatchString(id) { return fmt.Errorf("invalid module ID %q", id) }
  marks[id] = 1
  for _, dep := range m.Dependencies { if err := visit(dep); err != nil { return err } }
  marks[id] = 2
  ordered = append(ordered, m)
  return nil
 }
 for _, id := range ids { if err := visit(id); err != nil { return nil, err } }

 var global []Middleware
 for _, m := range ordered { global = append(global, m.Middleware...) }
 for _, m := range ordered {
  for _, d := range m.Commands {
   if err := validate(d); err != nil { return nil, fmt.Errorf("%s: %w", m.ID, err) }
   n := s.root
   for _, p := range strings.Split(d.Path, " ") {
    if n.command != nil { return nil, fmt.Errorf("command/branch collision: %s", d.Path) }
    if n.children[p] == nil { n.children[p] = &node{children: map[string]*node{}} }
    n = n.children[p]
   }
   if n.command != nil || len(n.children) != 0 { return nil, fmt.Errorf("command/branch collision: %s", d.Path) }
   def := cloneDefinition(d)
   n.command = &def
   s.definitions = append(s.definitions, def)
   chain := append(append([]Middleware(nil), global...), d.Middleware...)
   h := d.Run
   for i := len(chain)-1; i >= 0; i-- {
    if chain[i] == nil { return nil, fmt.Errorf("nil middleware in %s", d.Path) }
    h = chain[i](h)
    if h == nil { return nil, fmt.Errorf("middleware returned nil in %s", d.Path) }
   }
   s.handlers[d.Path] = h
  }
 }
 sort.Slice(s.definitions, func(i,j int) bool { return s.definitions[i].Path < s.definitions[j].Path })
 return s,nil
}

func validate(d Definition) error {
 parts := strings.Split(d.Path," ")
 if len(parts)>3 || d.Run == nil || len(d.Arguments)>25 || !validDescription(d.Description) {
  return fmt.Errorf("invalid definition %q", d.Path)
 }
 for _, p := range parts { if !namePattern.MatchString(p) { return fmt.Errorf("invalid path %q",d.Path) } }
 seen := map[string]bool{}
 for _, a := range d.Arguments {
  if !namePattern.MatchString(a.Name) || seen[a.Name] || !validDescription(a.Description) ||
     a.Kind < String || a.Kind > Boolean || (a.Suggest != nil && a.Kind != String) {
   return fmt.Errorf("invalid argument %q in %s", a.Name,d.Path)
  }
  seen[a.Name]=true
 }
 return nil
}
func validDescription(s string) bool {
 n := len([]rune(s))
 return n >= 1 && n <= 100
}

func (k *Kernel) Definitions() []Definition {
 s := k.active.Load()
 defs := make([]Definition,len(s.definitions))
 for i,d := range s.definitions { defs[i]=cloneDefinition(d) }
 return defs
}

func (s *snapshot) find(path string) *Definition {
 n:=s.root
 for _, p:=range strings.Split(path," ") {
  n=n.children[p]
  if n==nil { return nil }
 }
 return n.command
}

func permitted(d *Definition, inv Invocation) bool {
 return inv.Permissions & d.RequiredPermissions == d.RequiredPermissions
}

// Execute validates raw named arguments and invokes a handler from one immutable snapshot.
func (k *Kernel) Execute(ctx context.Context, inv Invocation, raw map[string]string) (string,error) {
 return execute(ctx,k.active.Load(),inv,raw)
}

func execute(ctx context.Context,s *snapshot,inv Invocation,raw map[string]string)(string,error){
 d:=s.find(inv.Path)
 if d==nil { return "",ErrNotFound }
 if !permitted(d,inv) { return "",ErrDenied }
 if len(raw)!=len(d.Arguments) { return "",ErrInvalid }
 inv.Values=make(map[string]any,len(raw))
 for _, a:=range d.Arguments {
  value,ok:=raw[a.Name]
  if !ok { return "",fmt.Errorf("%w: missing %s",ErrInvalid,a.Name) }
  switch a.Kind {
  case String: inv.Values[a.Name]=value
  case Integer:
   n,e:=strconv.ParseInt(value,10,64)
   if e!=nil { return "",fmt.Errorf("%w: %s must be an integer",ErrInvalid,a.Name) }
   inv.Values[a.Name]=n
  case Boolean:
   if value!="true" && value!="false" { return "",fmt.Errorf("%w: %s must be true or false",ErrInvalid,a.Name) }
   inv.Values[a.Name]=value=="true"
  }
 }
 return s.handlers[d.Path](ctx,inv)
}

// ExecuteText accepts tokenized, quoted or escaped text without Discord dependencies.
func (k *Kernel) ExecuteText(ctx context.Context, inv Invocation, input string)(string,error){
 tokens,err:=tokenize(input)
 if err!=nil { return "",err }
 s:=k.active.Load()
 n:=s.root
 for i,t:=range tokens {
  n=n.children[t]
  if n==nil { return "",ErrNotFound }
  if n.command!=nil {
   d:=n.command
   if len(tokens)-i-1!=len(d.Arguments) { return "",ErrInvalid }
   raw:=map[string]string{}
   for j,a:=range d.Arguments { raw[a.Name]=tokens[i+1+j] }
   inv.Path=d.Path
   return execute(ctx,s,inv,raw)
  }
 }
 return "",ErrNotFound
}

func tokenize(input string)([]string,error){
 var tokens []string
 var b strings.Builder
 var quote rune
 escaped,started:=false,false
 flush:=func(){ if started { tokens=append(tokens,b.String());b.Reset();started=false } }
 for _,r:=range input {
  if escaped { b.WriteRune(r);escaped=false;started=true;continue }
  if r=='\\' { escaped=true;started=true;continue }
  if quote!=0 { if r==quote { quote=0 } else { b.WriteRune(r) };continue }
  switch r {
  case '"','\'': quote=r;started=true
  case ' ','\t','\n','\r': flush()
  default: b.WriteRune(r);started=true
  }
 }
 if quote!=0 || escaped { return nil,fmt.Errorf("%w: unfinished quote or escape",ErrInvalid) }
 flush()
 return tokens,nil
}

// Suggestions returns up to 25 distinct prefix matches; authorization is checked first.
func (k *Kernel) Suggestions(ctx context.Context,inv Invocation,arg,prefix string) []string {
 d:=k.active.Load().find(inv.Path)
 if d==nil || !permitted(d,inv) { return nil }
 for _,a:=range d.Arguments {
  if a.Name!=arg || a.Suggest==nil { continue }
  var out []string
  seen:=map[string]bool{}
  for _,v:=range a.Suggest(ctx,inv,prefix) {
   if v!="" && len([]rune(v))<=100 && !seen[v] && strings.HasPrefix(strings.ToLower(v),strings.ToLower(prefix)) {
    out=append(out,v);seen[v]=true
    if len(out)==25 { break }
   }
  }
  return out
 }
 return nil
}
