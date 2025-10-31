package api

import (
	"gitlab.com/medevops/eth-pool/interfaces"
	"gitlab.com/medevops/eth-pool/repository/redis"
	"gitlab.com/medevops/eth-pool/util"
	"sync"
	"sync/atomic"
	"time"
)

type Service struct {
	config              *ApiConfig
	redisPool           *redis.RedisClient
	db                  interfaces.Repository
	hashrateWindow      time.Duration
	hashrateLargeWindow time.Duration
	stats               atomic.Value
	miners              map[string]*Entry
	minersMu            sync.RWMutex
	statsIntv           time.Duration
	minerPoolTimeout    time.Duration
	minerPoolChartIntv  int64
}

func NewService(cfg *ApiConfig, backend *redis.RedisClient, db interfaces.Repository) *Service {
	hashrateWindow := util.MustParseDuration(cfg.HashrateWindow)
	hashrateLargeWindow := util.MustParseDuration(cfg.HashrateLargeWindow)
	return &Service{
		config:              cfg,
		db:                  db,
		redisPool:           backend,
		hashrateWindow:      hashrateWindow,
		hashrateLargeWindow: hashrateLargeWindow,
		miners:              make(map[string]*Entry),
	}
}
