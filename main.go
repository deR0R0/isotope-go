package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/deR0R0/isotope-go/internal/commands"
	"github.com/deR0R0/isotope-go/internal/db"
	"github.com/deR0R0/isotope-go/internal/listeners"
	"github.com/deR0R0/isotope-go/internal/oauth"
	"github.com/deR0R0/isotope-go/webserver"
	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/snowflake/v2"
	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load()
	db.Init()
	oauth.Init()

	// parse our flags
	clearDevData := flag.Bool("clear-dev", false, "Clear Dev Data")
	dbOnly := flag.Bool("db-only", false, "Runs through database provisioning, then exits.")

	flag.Parse()

	if *dbOnly {
		return
	}

	if *clearDevData {
		db.DeleteUser(db.GetDB(), "668626305188757536")
		db.DeleteGuild(db.GetDB(), "1277325141587525682")
		return
	}

	// run the web server in a goroutine
	go func() {
		webserver.Run()
	}()

	var DISCORD_TOKEN = os.Getenv("DISCORD_TOKEN")

	// create the client
	slog.Info("creating the client")
	client, err := disgo.New(DISCORD_TOKEN,
		bot.WithEventManagerConfigOpts(
			bot.WithAsyncEventsEnabled(),
		),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(gateway.IntentGuilds, gateway.IntentGuildMembers, gateway.IntentDirectMessages, gateway.IntentGuildMessages, gateway.IntentMessageContent),
		),
		bot.WithCacheConfigOpts(
			cache.WithCaches(cache.FlagGuilds, cache.FlagRoles, cache.FlagMembers),
		),
		bot.WithEventListenerFunc(
			listeners.OnReady,
		),
		bot.WithEventListenerFunc(
			listeners.OnMemberJoin,
		),
	)

	if err != nil {
		slog.Error("error while making disgo instance: ", slog.Any("err", err))
		return
	}

	commands.SetClient(client)
	commands.InitRouter()

	defer client.Close(context.Background())

	// command loading
	if os.Getenv("APP_ENV") == "development" { // if we're in a development environment, only sync our commands with a certain guild
		slog.Info("syncing commands to TEST GUILD in a DEVELOPMENT environment.")
		guildId := snowflake.GetEnv("GUILD_TEST_ID")
		if guildId == 0 {
			slog.Error("missing environmental var \"GUILD_TEST_ID\" in a development environment.")
		} else {
			commands.SyncDev(&guildId)
		}
	} else {
		slog.Info("Syncing commands to GLOBAL in a PRODUCTION environment.")
		commands.Sync()
	}

	// actually connect to gateway
	slog.Info("connecting to gateway...")
	err = client.OpenGateway(context.TODO())
	if err != nil {
		slog.Error("could not connect to gateway.", slog.Any("err", err))
		panic("could not connect to gateway.")
	}

	// dont exit. wait for quit via ctrl c
	slog.Info("bot successfully connected. Waiting for exit via CTRL + C")
	s := make(chan os.Signal, 1)
	signal.Notify(s, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-s
}
