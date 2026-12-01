// Package discord translates DiscordGo slash commands into kernel invocations.
package discord

import (
 "context"
 "errors"
 "fmt"
 "log"
 "strings"

 "github.com/aliceblackrose/kitsune/command"
 "github.com/bwmarrin/discordgo"
)

type Adapter struct { Kernel *command.Kernel }

// Definitions compiles a snapshot into Discord's root/subcommand/group schema.
func (a Adapter) Definitions() ([]*discordgo.ApplicationCommand,error) {
 var roots []*discordgo.ApplicationCommand
 byName:=map[string]*discordgo.ApplicationCommand{}
 for _,d:=range a.Kernel.Definitions(){
  p:=strings.Split(d.Path," ")
  root:=byName[p[0]]
  if root==nil {
   root=&discordgo.ApplicationCommand{Name:p[0],Description:"Commands for "+p[0],Type:discordgo.ChatApplicationCommand}
   byName[p[0]]=root;roots=append(roots,root)
  }
  var args []*discordgo.ApplicationCommandOption
  for _,arg:=range d.Arguments {
   typ:=discordgo.ApplicationCommandOptionString
   switch arg.Kind {
   case command.Integer: typ=discordgo.ApplicationCommandOptionInteger
   case command.Boolean: typ=discordgo.ApplicationCommandOptionBoolean
   }
   args=append(args,&discordgo.ApplicationCommandOption{Name:arg.Name,Description:arg.Description,Type:typ,Required:true,Autocomplete:arg.Suggest!=nil})
  }
  if len(p)==1 { root.Description=d.Description;root.Options=args;continue }
  sub:=&discordgo.ApplicationCommandOption{Name:p[len(p)-1],Description:d.Description,Type:discordgo.ApplicationCommandOptionSubCommand,Options:args}
  if len(p)==2 {
   for _,o:=range root.Options { if o.Name==sub.Name { return nil,fmt.Errorf("duplicate option %s",d.Path) } }
   root.Options=append(root.Options,sub)
   continue
  }
  var group *discordgo.ApplicationCommandOption
  for _,o:=range root.Options { if o.Name==p[1] { group=o;break } }
  if group==nil {
   group=&discordgo.ApplicationCommandOption{Name:p[1],Description:"Commands for "+p[1],Type:discordgo.ApplicationCommandOptionSubCommandGroup}
   root.Options=append(root.Options,group)
  }
  group.Options=append(group.Options,sub)
  if len(group.Options)>25 { return nil,fmt.Errorf("too many subcommands in %s %s",p[0],p[1]) }
 }
 if len(roots)>100 { return nil,errors.New("too many root commands") }
 for _,r:=range roots { if len(r.Options)>25 { return nil,fmt.Errorf("too many options in %s",r.Name) } }
 return roots,nil
}

// Sync upserts commands owned by this kernel, preserving unrelated application commands.
// Removed commands are not deleted automatically; see README.
func (a Adapter) Sync(s *discordgo.Session,appID,guildID string) error {
 defs,err:=a.Definitions()
 if err!=nil { return err }
 for _,d:=range defs {
  if _,err=s.ApplicationCommandCreate(appID,guildID,d);err!=nil { return fmt.Errorf("register /%s: %w",d.Name,err) }
 }
 return nil
}

func decode(data discordgo.ApplicationCommandInteractionData)(string,map[string]string,string) {
 path:=data.Name
 options:=data.Options
 for len(options)==1 && (options[0].Type==discordgo.ApplicationCommandOptionSubCommand || options[0].Type==discordgo.ApplicationCommandOptionSubCommandGroup) {
  path+=" "+options[0].Name
  options=options[0].Options
 }
 raw:=map[string]string{}
 focused:=""
 for _,o:=range options {
  raw[o.Name]=fmt.Sprint(o.Value)
  // Discord integer options are JSON numbers (float64), not exponent-form strings.
  if o.Type==discordgo.ApplicationCommandOptionInteger {
   if n,ok:=o.Value.(float64);ok { raw[o.Name]=fmt.Sprintf("%.0f",n) }
  }
  if o.Focused { focused=o.Name }
 }
 return path,raw,focused
}

func (a Adapter) Handle(s *discordgo.Session,i *discordgo.InteractionCreate) {
 if i.Type!=discordgo.InteractionApplicationCommand && i.Type!=discordgo.InteractionApplicationCommandAutocomplete { return }
 data:=i.ApplicationCommandData()
 if data.CommandType!=discordgo.ChatApplicationCommand { return }
 path,raw,focused:=decode(data)
 inv:=command.Invocation{Path:path,GuildID:i.GuildID,ChannelID:i.ChannelID}
 if i.Member!=nil {
  inv.Permissions=uint64(i.Member.Permissions)
  if i.Member.User!=nil { inv.UserID=i.Member.User.ID }
 } else if i.User!=nil { inv.UserID=i.User.ID }
 if i.Type==discordgo.InteractionApplicationCommandAutocomplete {
  choices:=make([]*discordgo.ApplicationCommandOptionChoice,0)
  for _,v:=range a.Kernel.Suggestions(context.Background(),inv,focused,raw[focused]) {
   choices=append(choices,&discordgo.ApplicationCommandOptionChoice{Name:v,Value:v})
  }
  if err:=s.InteractionRespond(i.Interaction,&discordgo.InteractionResponse{Type:discordgo.InteractionApplicationCommandAutocompleteResult,Data:&discordgo.InteractionResponseData{Choices:choices}});err!=nil { log.Printf("autocomplete response: %v",err) }
  return
 }
 // Acknowledge before running arbitrary handlers; complete via original response edit.
 if err:=s.InteractionRespond(i.Interaction,&discordgo.InteractionResponse{Type:discordgo.InteractionResponseDeferredChannelMessageWithSource,Data:&discordgo.InteractionResponseData{Flags:discordgo.MessageFlagsEphemeral}});err!=nil { log.Printf("acknowledge command: %v",err);return }
 reply,err:=a.Kernel.Execute(context.Background(),inv,raw)
 if err!=nil {
  switch {
  case errors.Is(err,command.ErrDenied): reply="You do not have permission to use this command."
  case errors.Is(err,command.ErrInvalid): reply="Invalid command arguments."
  case errors.Is(err,command.ErrNotFound): reply="Unknown or disabled command."
  default: log.Printf("command %s failed: %v",path,err);reply="Command failed."
  }
 }
 if reply=="" { reply="Done." }
 // Discord messages are limited to 2000 characters.
 runes:=[]rune(reply)
 if len(runes)>1000 { reply=string(runes[:1000])+"…" }
 mentions:=&discordgo.MessageAllowedMentions{Parse:[]discordgo.AllowedMentionType{}}
 if _,err:=s.InteractionResponseEdit(i.Interaction,&discordgo.WebhookEdit{Content:&reply,AllowedMentions:mentions});err!=nil { log.Printf("edit response: %v",err) }
}
