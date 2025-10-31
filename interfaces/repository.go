package interfaces

import (
	"context"
	mapset "github.com/deckarep/golang-set"
	"gitlab.com/medevops/eth-pool/repository"
	"gitlab.com/medevops/eth-pool/repository/types"
	"math/big"
	"time"
)

type Repository interface {
	CreateAccount(ctx context.Context, user string, pass []byte) error
	GetAccountPassword(ctx context.Context, id string) (string, string, error)
	GetAllMinerAccount(ctx context.Context, duration time.Duration, minerChartIntvSec int64) ([]*repository.MinerChartSelect, error)

	WriteCandidates(ctx context.Context, height uint64, params []string, nowTime string, ts int64, roundDiff int64, totalShares int64) error
	GetCandidates(ctx context.Context, maxHeight int64) ([]*types.BlockData, error)

	CheckTimeMinerCharts(ctx context.Context, miner *repository.MinerChartSelect, ts int64, minerChartIntvSec int64) bool
	GetPoolBalanceByOnce(ctx context.Context, maxHeight, minHeight int64, coin string) (*big.Int, int64, error)
	IsMinerExists(ctx context.Context, login string) (bool, error)
	GetMinerCharts(ctx context.Context, hashNum int64, chartIntv int64, login string, ts int64) (stats []*types.MinerCharts, err error)
	UpdatePayoutLimit(ctx context.Context, login string, dgcValue string) bool
	GetIpInboundList(ctx context.Context) ([]*types.InboundIpList, error)
	DelIpInbound(ctx context.Context, ip string) bool
	GetIdInboundList(ctx context.Context) ([]*types.InboundIdList, error)
	SaveIdInbound(ctx context.Context, id, rule string) bool
	SaveIpInbound(ctx context.Context, ip, rule string) bool
	DelIdInbound(ctx context.Context, id string) bool
	GetLikeMinerSubList(ctx context.Context, addr string) ([]*types.DevSubList, error)
	GetMinerSubList(ctx context.Context, devId string) ([]*types.DevSubList, error)
	SaveSubIdIndex(ctx context.Context, devId, subId string, amount int64) error
	DelSubIdIndex(ctx context.Context, devId, subId string) bool
	WriteMinerCharts(ctx context.Context, time1 int64, time2, k string, hash, largeHash, workerOnline int64, share int64, report int64) error
	CollectLuckStats(ctx context.Context, id int64) ([]*types.BlockData, error)
	CollectStats(ctx context.Context, maxBlocks int64) ([]*types.BlockData, []*types.BlockData, []*types.BlockData, int, []map[string]interface{}, int64, error)
	GetMinerStats(ctx context.Context, login string, maxPayments int64) (map[string]interface{}, error)
	GetChartRewardList(ctx context.Context, login string, maxList int) ([]*types.RewardData, error)
	GetAllPayments(ctx context.Context, maxPayments int64) ([]map[string]interface{}, int64, error)
	WritePendingOrphans(ctx context.Context, blocks []*types.BlockData) error
	GetBanWhitelist(ctx context.Context) (mapset.Set, error)
	WriteImmatureError(ctx context.Context, block *types.BlockData, blockState int, errNum int) error
	WriteImmatureBlock(ctx context.Context, block *types.BlockData, roundRewards map[string]int64, percents map[string]*big.Rat) error
	GetImmatureBlocks(ctx context.Context, maxHeight int64) ([]*types.BlockData, error)
	GetPayees(ctx context.Context, max string) ([]*repository.Payees, error)
	UpdateBalance(ctx context.Context, login string, amount int64, gasFee int64, coin string) (int, error)
	WritePayment(ctx context.Context, login, txHash string, amount int64, gasFee int64, coin string, from string) error
	WriteOrphan(ctx context.Context, block *types.BlockData) error
	WriteMaturedBlock(ctx context.Context, block *types.BlockData, roundRewards map[string]int64, percents map[string]*big.Rat) error
	ChoiceSubMiner(ctx context.Context, login string) ([]string, map[string]int)
	ChoiceSubMiner2(ctx context.Context, login string) (map[string]int64, int64)

	WriteBlock(ctx context.Context, login, id string, params []string, diff, roundDiff int64, height uint64, window time.Duration, hostname string) error
	WriteShare(ctx context.Context, login, id string, params []string, diff int64, height uint64, window time.Duration, hostname string) error
}
