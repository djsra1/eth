//go:build go1.17
// +build go1.17

package main

import (
	"encoding/json"
	"github.com/rs/zerolog"
	"gitlab.com/medevops/eth-pool/hook"
	"gitlab.com/medevops/eth-pool/interfaces"
	"gitlab.com/medevops/eth-pool/pkg/postgresql"
	"gitlab.com/medevops/eth-pool/pkg/zlog"
	"gitlab.com/medevops/eth-pool/repository/postgres"
	"gitlab.com/medevops/eth-pool/repository/redis"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/yvasiyarov/gorelic"

	"gitlab.com/medevops/eth-pool/api"
	"gitlab.com/medevops/eth-pool/payouts"
	"gitlab.com/medevops/eth-pool/proxy"
)

var cfg proxy.Config
var backend *redis.RedisClient
var logger *zerolog.Logger
var db interfaces.Repository

func startProxy() {
	s := proxy.NewProxy(&cfg, backend, db, logger)
	s.Start()
}

func startApi() {
	s := api.NewApiServer(&cfg.Api, cfg.Coin, cfg.Name, backend, db, logger)
	s.Start()
}

func startBlockUnlocker() {
	u := payouts.NewBlockUnlocker(&cfg.BlockUnlocker, backend, db, logger)
	u.Start()
}

func startPayoutsProcessor() {
	u := payouts.NewPayoutsProcessor(&cfg.Payouts, backend, db, logger)
	u.Start()
}

func startNewrelic() {
	if cfg.NewrelicEnabled {
		nr := gorelic.NewAgent()
		nr.Verbose = cfg.NewrelicVerbose
		nr.NewrelicLicense = cfg.NewrelicKey
		nr.NewrelicName = cfg.NewrelicName
		nr.Run()
	}
}

func readConfig(cfg *proxy.Config) {
	configFileName := "config.json"
	if len(os.Args) > 1 {
		configFileName = os.Args[1]
	}
	configFileName, _ = filepath.Abs(configFileName)
	logger.Printf("Loading config: %v", configFileName)

	configFile, err := os.Open(configFileName)
	if err != nil {
		logger.Error().Msgf("File error: ", err.Error())
	}
	defer configFile.Close()
	jsonParser := json.NewDecoder(configFile)
	if err = jsonParser.Decode(&cfg); err != nil {
		logger.Error().Msgf("Config error: ", err.Error())
	}

	if cfg.Database.Coin == "" {
		cfg.Database.Coin = cfg.Coin
		cfg.Database.Threshold = cfg.Payouts.Threshold
	}

	cfg.Api.Threshold = cfg.Payouts.Threshold
	cfg.Api.Coin = cfg.Coin
	cfg.Api.Name = cfg.Name
	cfg.Api.Depth = cfg.BlockUnlocker.Depth
}

// @title           Eth Pool
// @version         1.0
// @description     This is eth mining pool.

// @host      localhost:8080
// @BasePath  /

// @securityDefinitions.apikey BearerAuth
// @in                         header
// @name                       Authorization
func main() {
	logger = zlog.InitLogger()
	readConfig(&cfg)
	rand.Seed(time.Now().UnixNano())

	if cfg.Threads > 0 {
		runtime.GOMAXPROCS(cfg.Threads)
		logger.Info().Msgf("Running with %v threads", cfg.Threads)

		if cfg.Threads < cfg.Payouts.ConcurrentTx {
			logger.Info().Msgf("The goroutine is smaller than the payout thread GOMAXPROCS:%v > ConcurrentTx:%v ", cfg.Threads, cfg.Payouts.ConcurrentTx)
		}
	}

	startNewrelic()
	logger.Info().Msgf("Connecting to Redis %s", cfg.Redis.Endpoint)
	backend = redis.NewRedisClient(&cfg.Redis, cfg.Coin, cfg.Proxy.Difficulty, cfg.Pplns)
	pong, err := backend.Check()
	if err != nil {
		logger.Error().Msgf("Can't establish connection to Redis: %v", err)
	} else {
		logger.Info().Msgf("Redis check reply: %v", pong)
	}

	pgxPool, err := postgresql.NewPgxConn(&cfg.Database)
	if err != nil {
		logger.Error().Msgf("Database error: %+v", err)
	}

	db = postgres.NewRepository(pgxPool, logger, &cfg.Database, cfg.Proxy.Difficulty, backend)
	backend.SetDB(db)

	logger.Info().Msgf("Connected to database %v:%v", cfg.Database.Endpoint, cfg.Database.Port)

	if cfg.Proxy.Enabled {
		go startProxy()
	}
	if cfg.Api.Enabled {
		go startApi()
	}
	if cfg.BlockUnlocker.Enabled {
		go startBlockUnlocker()
	}
	if cfg.Payouts.Enabled {
		go startPayoutsProcessor()
	}

	hook.Listen(logger)
}
