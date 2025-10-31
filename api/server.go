package api

import (
	"context"
	"fmt"
	"github.com/rs/cors"
	"github.com/rs/zerolog"
	httpSwagger "github.com/swaggo/http-swagger"
	_ "gitlab.com/medevops/eth-pool/docs"
	"gitlab.com/medevops/eth-pool/interfaces"
	"gitlab.com/medevops/eth-pool/repository/redis"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/mux"
	"gitlab.com/medevops/eth-pool/util"
)

type ApiConfig struct {
	Enabled                 bool   `json:"enabled"`
	Listen                  string `json:"listen"`
	PoolChartsNum           int64  `json:"poolChartsNum"`
	MinerChartsNum          int64  `json:"minerChartsNum"`
	PoolChartInterval       string `json:"poolChartInterval"`
	MinerChartCheckInterval string `json:"minerChartCheckInterval"`
	MinerChartInterval      string `json:"minerChartInterval"`
	MinerPoolTimeout        string `json:"minerPoolTimeout"`
	StatsCollectInterval    string `json:"statsCollectInterval"`
	HashrateWindow          string `json:"hashrateWindow"`
	HashrateLargeWindow     string `json:"hashrateLargeWindow"`
	LuckWindow              []int  `json:"luckWindow"`
	Payments                int64  `json:"payments"`
	Blocks                  int64  `json:"blocks"`
	PurgeOnly               bool   `json:"purgeOnly"`
	PurgeInterval           string `json:"purgeInterval"`
	Coin                    string
	Name                    string
	Depth                   int64
	// In Shannon
	Threshold    int64  `json:"threshold"`
	AccessSecret string `json:"AccessSecret"`
}

type ApiServer struct {
	config              *ApiConfig
	redisPool           *redis.RedisClient
	db                  interfaces.Repository
	service             *Service
	hashrateWindow      time.Duration
	hashrateLargeWindow time.Duration
	stats               atomic.Value
	miners              map[string]*Entry
	minersMu            sync.RWMutex
	statsIntv           time.Duration
	minerPoolTimeout    time.Duration
	minerPoolChartIntv  int64
	logger              *zerolog.Logger

	//poolChartIntv       time.Duration
	//minerChartIntv      time.Duration
}

type Entry struct {
	stats     map[string]interface{}
	updatedAt int64
}

const (
	basicTokenExpiration   = int64(15)
	unLimitTokenExpiration = int64(26280000)
)

func NewApiServer(cfg *ApiConfig, coin string, name string, backend *redis.RedisClient, db interfaces.Repository, logger *zerolog.Logger) *ApiServer {
	hashrateWindow := util.MustParseDuration(cfg.HashrateWindow)
	hashrateLargeWindow := util.MustParseDuration(cfg.HashrateLargeWindow)
	return &ApiServer{
		config:              cfg,
		redisPool:           backend,
		service:             NewService(cfg, backend, db),
		hashrateWindow:      hashrateWindow,
		hashrateLargeWindow: hashrateLargeWindow,
		miners:              make(map[string]*Entry),
		logger:              logger,
		db:                  db,
	}
}

func (s *ApiServer) Start() {
	if s.config.PurgeOnly {
		log.Printf("Starting API in purge-only mode")
	} else {
		log.Printf("Starting API on %v", s.config.Listen)
	}
	ctx := context.Background()

	s.statsIntv = util.MustParseDuration(s.config.StatsCollectInterval)
	statsTimer := time.NewTimer(s.statsIntv)
	log.Printf("Set stats collect interval to %v", s.statsIntv)

	purgeIntv := util.MustParseDuration(s.config.PurgeInterval)
	purgeTimer := time.NewTimer(purgeIntv)
	log.Printf("Set purge interval to %v", purgeIntv)

	poolChartIntv := util.MustParseDuration(s.config.PoolChartInterval)
	poolChartTimer := time.NewTimer(poolChartIntv)
	s.minerPoolChartIntv = poolChartIntv.Milliseconds() / 1000
	log.Printf("Set pool chart interval to %v", poolChartIntv)

	minerChartCheckIntv := util.MustParseDuration(s.config.MinerChartCheckInterval)
	minerChartTimer := time.NewTimer(minerChartCheckIntv)

	minerChartIntv := util.MustParseDuration(s.config.MinerChartInterval)
	minerChartIntvSec := int64(minerChartIntv.Minutes() * 60)
	log.Printf("Set miner chart interval to %v %v", minerChartCheckIntv, minerChartIntvSec)

	s.minerPoolTimeout = util.MustParseDuration(s.config.MinerPoolTimeout)

	sort.Ints(s.config.LuckWindow)

	if s.config.PurgeOnly {
		s.purgeStale()
	} else {
		s.purgeStale()
		s.collectStats(ctx)
	}

	go func() {
		for {
			select {
			case <-statsTimer.C:
				if !s.config.PurgeOnly {
					s.collectStats(ctx)
				}
				statsTimer.Reset(s.statsIntv)
			case <-purgeTimer.C:
				s.purgeStale()
				purgeTimer.Reset(purgeIntv)
			}
		}
	}()

	go func() {
		for {
			select {
			case <-poolChartTimer.C:
				s.collectPoolCharts()

				poolChartTimer.Reset(poolChartIntv)
			case <-minerChartTimer.C:
				miners, err := s.db.GetAllMinerAccount(ctx, s.minerPoolTimeout, minerChartIntvSec)
				if err != nil {
					log.Println("Get all miners account error: ", err)
				}

				ts := util.MakeTimestamp() / 1000

				for _, miner := range miners {

					if ok := s.db.CheckTimeMinerCharts(ctx, miner, ts, minerChartIntvSec); ok {
						reportedHash, _ := s.redisPool.GetAllReportedtHashrate(miner.Addr)

						online, _, totalHashrate, currentHashrate := s.redisPool.CollectWorkersStatsEx(s.hashrateWindow, s.hashrateLargeWindow, miner.Addr)
						// stats, _ := s.redisPool.CollectWorkersStats(s.hashrateWindow, s.hashrateLargeWindow, miner.Addr)
						s.collectMinerCharts(ctx, miner.Addr, currentHashrate, totalHashrate, online, int64(miner.Share), reportedHash)
					}
				}
				minerChartTimer.Reset(minerChartCheckIntv)
			}
		}
	}()

	if !s.config.PurgeOnly {
		s.listen()
	}
}

func (s *ApiServer) listen() {
	r := mux.NewRouter()
	//apiRouter := r.GetRoute("api")
	//apiRouter.
	r.PathPrefix("/api/swagger").Handler(httpSwagger.WrapHandler)

	r.HandleFunc("/api/stats", s.StatsIndex)
	r.HandleFunc("/api/miners", s.MinersIndex)
	r.HandleFunc("/api/blocks", s.BlocksIndex)
	r.HandleFunc("/api/payments", s.PaymentsIndex)
	r.HandleFunc("/api/accounts/{login:0x[0-9a-fA-F]{40}}", s.AccountIndex)
	r.HandleFunc("/user/accounts/{login:0x[0-9a-fA-F]{40}}", s.AccountExIndex)
	r.HandleFunc("/user/payout/{login:0x[0-9a-fA-F]{40}}/{value:[0-9]+}", s.PayoutLimitIndex)
	r.HandleFunc("/signin", s.SignInIndex)
	r.HandleFunc("/signup", s.SignUpIndex)
	r.HandleFunc("/api/reglist", s.GetAccountListIndex)
	r.HandleFunc("/token", s.GetTokenIndex).Methods("POST")
	r.HandleFunc("/api/inbounds", s.InboundListIndex)
	r.HandleFunc("/api/saveinbound", s.SaveInboundIndex)
	r.HandleFunc("/api/delinbound", s.DelInboundIndex)
	r.HandleFunc("/api/idbounds", s.DevIdInboundListIndex)
	r.HandleFunc("/api/saveidbound", s.SaveDevIdInboundIndex)
	r.HandleFunc("/api/delidbound", s.DelIDboundIndex)
	r.HandleFunc("/api/devsearch", s.GetLikeDevSubListIndex)
	r.HandleFunc("/api/addsubid", s.SaveSubIdIndex)
	r.HandleFunc("/api/delsubid", s.DelSubIdIndex)

	r.HandleFunc("/test", s.TestIndex)

	//r.HandleFunc("/api/accounts/{login:0x[0-9a-fA-F]{40}}/{personal:0x[0-9a-fA-F]{40}}", s.AccountIndexEx)
	r.NotFoundHandler = http.HandlerFunc(notFound)
	//r.Use(s.authenticationMiddleware) // todo need to return auth

	err := r.Walk(func(route *mux.Route, router *mux.Router, ancestors []*mux.Route) error {
		pathTemplate, err := route.GetPathTemplate()
		if err == nil {
			fmt.Println("ROUTE:", pathTemplate)
		}
		pathRegexp, err := route.GetPathRegexp()
		if err == nil {
			fmt.Println("Path regexp:", pathRegexp)
		}
		queriesTemplates, err := route.GetQueriesTemplates()
		if err == nil {
			fmt.Println("Queries templates:", strings.Join(queriesTemplates, ","))
		}
		queriesRegexps, err := route.GetQueriesRegexp()
		if err == nil {
			fmt.Println("Queries regexps:", strings.Join(queriesRegexps, ","))
		}
		methods, err := route.GetMethods()
		if err == nil {
			fmt.Println("Methods:", strings.Join(methods, ","))
		}
		fmt.Println("=============================================================================================")
		return nil
	})

	err = http.ListenAndServe(s.config.Listen, cors.New(cors.Options{
		AllowedOrigins:     []string{"http://127.0.0.1:3000", "http://127.0.0.1:8080"},
		AllowedMethods:     []string{"GET", "HEAD", "POST", "PUT", "OPTIONS", "DELETE", "PATCH"},
		AllowedHeaders:     []string{"Access-Control-Allow-Origin", "X-Requested-With", "Content-Type", "Authorization", "Access-Control-Request-Method", "Access-Control-Request-Headers", "Origin"},
		OptionsPassthrough: true,
		AllowCredentials:   true,
		Debug:              false,
	}).Handler(r))

	if err != nil {
		log.Fatalf("Failed to start API: %v", err)
	}
}
