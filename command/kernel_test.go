package command

import (
 "context"
 "errors"
 "fmt"
 "testing"
)

func def(path string) Definition {
 return Definition{Path:path,Description:"test",Run:func(_ context.Context,i Invocation)(string,error){return fmt.Sprint(i.Values["x"]),nil}}
}

func TestCompositionAndRollback(t *testing.T){
 k:=New()
 a:=def("server ping")
 b:=def("server echo")
 b.Arguments=[]Argument{{Name:"x",Description:"text",Kind:String}}
 if err:=k.Install(Module{ID:"a",Commands:[]Definition{a}});err!=nil{t.Fatal(err)}
 if err:=k.Install(Module{ID:"b",Dependencies:[]string{"a"},Commands:[]Definition{b}});err!=nil{t.Fatal(err)}
 if err:=k.Install(Module{ID:"collision",Commands:[]Definition{b}});err==nil{t.Fatal("accepted duplicate")}
 if err:=k.Uninstall("a");err==nil{t.Fatal("removed dependency")}
 got,err:=k.ExecuteText(context.Background(),Invocation{},`server echo "hello world"`)
 if err!=nil || got!="hello world"{t.Fatalf("%q %v",got,err)}
 if err:=k.Uninstall("b");err!=nil{t.Fatal(err)}
 if _,err:=k.ExecuteText(context.Background(),Invocation{},"server echo x");!errors.Is(err,ErrNotFound){t.Fatal(err)}
}

func TestAuthorizationAndTypedArguments(t *testing.T){
 k:=New()
 d:=def("number")
 d.RequiredPermissions=4
 d.Arguments=[]Argument{{Name:"x",Description:"integer",Kind:Integer}}
 if err:=k.Install(Module{ID:"number",Commands:[]Definition{d}});err!=nil{t.Fatal(err)}
 inv:=Invocation{Path:"number"}
 if _,err:=k.Execute(context.Background(),inv,map[string]string{"x":"1"});!errors.Is(err,ErrDenied){t.Fatal(err)}
 inv.Permissions=4
 if _,err:=k.Execute(context.Background(),inv,map[string]string{"x":"bad"});!errors.Is(err,ErrInvalid){t.Fatal(err)}
 if got,err:=k.Execute(context.Background(),inv,map[string]string{"x":"12"});err!=nil || got!="12"{t.Fatalf("%q %v",got,err)}
}

func TestMiddlewareAndReplace(t *testing.T){
 k:=New()
 wrap:=func(next Handler)Handler{return func(ctx context.Context,i Invocation)(string,error){v,e:=next(ctx,i);return "["+v+"]",e}}
 d:=def("ping")
 if err:=k.Install(Module{ID:"base",Commands:[]Definition{d},Middleware:[]Middleware{wrap}});err!=nil{t.Fatal(err)}
 d.Run=func(context.Context,Invocation)(string,error){return "new",nil}
 if err:=k.Replace(Module{ID:"base",Commands:[]Definition{d},Middleware:[]Middleware{wrap}});err!=nil{t.Fatal(err)}
 if got,err:=k.ExecuteText(context.Background(),Invocation{},"ping");err!=nil||got!="[new]"{t.Fatalf("%q %v",got,err)}
}

func TestSuggestionsAndCycle(t *testing.T){
 k:=New()
 d:=def("color")
 d.RequiredPermissions=2
 d.Arguments=[]Argument{{Name:"x",Description:"color",Kind:String,Suggest:func(context.Context,Invocation,string)[]string{return []string{"red","red","blue"}}}}
 if err:=k.Install(Module{ID:"a",Commands:[]Definition{d}});err!=nil{t.Fatal(err)}
 inv:=Invocation{Path:"color"}
 if len(k.Suggestions(context.Background(),inv,"x","r"))!=0{t.Fatal("leaked suggestions")}
 inv.Permissions=2
 if got:=k.Suggestions(context.Background(),inv,"x","r");len(got)!=1||got[0]!="red"{t.Fatal(got)}
 if err:=k.Install(Module{ID:"b",Dependencies:[]string{"a"}});err!=nil{t.Fatal(err)}
 if err:=k.Replace(Module{ID:"a",Dependencies:[]string{"b"}});err==nil{t.Fatal("accepted cycle")}
}
