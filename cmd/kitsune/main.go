package main

import (
 "log"
 "os"
 "os/signal"
 "syscall"

 "github.com/aliceblackrose/kitsune/adapter/discord"
 "github.com/aliceblackrose/kitsune/command"
 "github.com/aliceblackrose/kitsune/modules/basic"
 "github.com/bwmarrin/discordgo"
)

func main(){
 if err:=run();err!=nil { log.Fatal(err) }
}

func run() error {
 token:=os.Getenv("DISCORD_TOKEN")
 if token=="" { log.Print("DISCORD_TOKEN is required");return os.ErrInvalid }
 k:=command.New()
 if err:=k.Install(basic.Module());err!=nil{return err}
 a:=discord.Adapter{Kernel:k}
 s,err:=discordgo.New("Bot "+token)
 if err!=nil{return err}
 s.Identify.Intents=discordgo.IntentsGuilds
 s.AddHandler(a.Handle)
 if err=s.Open();err!=nil{return err}
 defer s.Close()
 app,err:=s.Application("@me")
 if err!=nil{return err}
 if err=a.Sync(s,app.ID,os.Getenv("DISCORD_GUILD_ID"));err!=nil{return err}
 log.Print("Kitsune command kernel is ready")
 stop:=make(chan os.Signal,1)
 signal.Notify(stop,os.Interrupt,syscall.SIGTERM)
 defer signal.Stop(stop)
 <-stop
 return nil
}
