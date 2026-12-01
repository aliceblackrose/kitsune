package basic

import (
 "context"
 "fmt"
 "github.com/aliceblackrose/kitsune/command"
)

func Module() command.Module {
 return command.Module{ID:"basic",Commands:[]command.Definition{
  {Path:"ping",Description:"Check whether Kitsune is responding",Run:func(context.Context,command.Invocation)(string,error){return "Pong!",nil}},
  {Path:"kitsune echo",Description:"Repeat a message",Arguments:[]command.Argument{
   {Name:"message",Description:"Message to repeat",Kind:command.String},
  },Run:func(_ context.Context,i command.Invocation)(string,error){return i.Values["message"].(string),nil}},
  {Path:"kitsune color",Description:"Choose a color",Arguments:[]command.Argument{
   {Name:"name",Description:"Color name",Kind:command.String,Suggest:func(context.Context,command.Invocation,string)[]string{return []string{"red","green","blue","purple"}}},
  },Run:func(_ context.Context,i command.Invocation)(string,error){return fmt.Sprintf("Color: %s",i.Values["name"]),nil}},
 }}
}
