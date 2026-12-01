package discord

import (
 "context"
 "testing"
 "github.com/aliceblackrose/kitsune/command"
 "github.com/bwmarrin/discordgo"
)

func TestCompileAndDecode(t *testing.T){
 k:=command.New()
 run:=func(context.Context,command.Invocation)(string,error){return "",nil}
 for idx,d:=range []command.Definition{
  {Path:"server admin ping",Description:"ping",Run:run},
  {Path:"server echo",Description:"echo",Run:run,Arguments:[]command.Argument{{Name:"number",Description:"number",Kind:command.Integer}}},
 }{
  if err:=k.Install(command.Module{ID:[]string{"admin","echo"}[idx],Commands:[]command.Definition{d}});err!=nil{t.Fatal(err)}
 }
 a:=Adapter{Kernel:k}
 roots,err:=a.Definitions()
 if err!=nil||len(roots)!=1||len(roots[0].Options)!=2{t.Fatalf("%v %v",roots,err)}
 data:=discordgo.ApplicationCommandInteractionData{Name:"server",Options:[]*discordgo.ApplicationCommandInteractionDataOption{
  {Name:"echo",Type:discordgo.ApplicationCommandOptionSubCommand,Options:[]*discordgo.ApplicationCommandInteractionDataOption{{Name:"number",Type:discordgo.ApplicationCommandOptionInteger,Value:float64(123456789)}}},
 }}
 path,raw,_:=decode(data)
 if path!="server echo"||raw["number"]!="123456789"{t.Fatalf("%s %v",path,raw)}
}
