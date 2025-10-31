package api

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/mux"
	"gitlab.com/medevops/eth-pool/util"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func notFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
}

func (s *ApiServer) ServerError(w http.ResponseWriter, r *http.Request, errMsg string) {
	w.WriteHeader(http.StatusUnauthorized)
	err := json.NewEncoder(w).Encode(map[string]string{
		"msg": errMsg,
	})

	if err != nil {
		s.logger.Error().Msgf("unable to return err msg: %s", err.Error())
	}

	return
}

func (s *ApiServer) ErrorWrite(w http.ResponseWriter, errorStr string) {
	reply := make(map[string]interface{})
	reply["state"] = "false"
	reply["msg"] = errorStr

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) StatsIndex(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)

	reply := make(map[string]interface{})
	nodes, err := s.redisPool.GetNodeStates()
	if err != nil {
		s.logger.Error().Msgf("Failed to get nodes stats from redisPool: %v", err)
	}
	reply["nodes"] = nodes

	stats := s.getStats()
	if stats != nil {
		reply["now"] = util.MakeTimestamp()
		reply["stats"] = stats["stats"]
		reply["poolCharts"] = stats["poolCharts"]
		reply["hashrate"] = stats["hashrate"]
		reply["minersTotal"] = stats["minersTotal"]
		reply["maturedTotal"] = stats["maturedTotal"]
		reply["immatureTotal"] = stats["immatureTotal"]
		reply["candidatesTotal"] = stats["candidatesTotal"]
	}

	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) MinersIndex(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)

	reply := make(map[string]interface{})
	stats := s.getStats()
	if stats != nil {
		reply["now"] = util.MakeTimestamp()
		reply["miners"] = stats["miners"]
		reply["hashrate"] = stats["hashrate"]
		reply["minersTotal"] = stats["minersTotal"]
	}

	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) BlocksIndex(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)

	reply := make(map[string]interface{})
	stats := s.getStats()
	if stats != nil {
		reply["matured"] = stats["matured"]
		reply["maturedTotal"] = stats["maturedTotal"]
		reply["immature"] = stats["immature"]
		reply["immatureTotal"] = stats["immatureTotal"]
		reply["candidates"] = stats["candidates"]
		reply["candidatesTotal"] = stats["candidatesTotal"]
		reply["luck"] = stats["luck"]
	}

	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) PaymentsIndex(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)

	reply := make(map[string]interface{})
	stats := s.getStats()
	if stats != nil {
		reply["payments"] = stats["payments"]
		reply["paymentsTotal"] = stats["paymentsTotal"]
	}

	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) TestIndex(w http.ResponseWriter, r *http.Request) {
	expiration := time.Now().Add(365 * 24 * time.Hour)
	cookie := http.Cookie{Name: "csrftsfdasoken", Value: "abcd", Expires: expiration}
	http.SetCookie(w, &cookie)

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(map[string]string{
		"test": "test",
	})
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) AccountIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	login := strings.ToLower(mux.Vars(r)["login"])
	s.minersMu.Lock()
	defer s.minersMu.Unlock()

	reply, ok := s.miners[login]
	now := util.MakeTimestamp()
	ts := now / 1000
	cacheIntv := int64(s.statsIntv / time.Millisecond)
	// Refresh stats if stale
	if !ok || reply.updatedAt < now-cacheIntv {
		exist, err := s.db.IsMinerExists(ctx, login)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			s.logger.Error().Msgf("Failed to fetch stats from redisPool: %v", err)
			return
		}
		if !exist {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		stats, err := s.redisPool.GetMinerStats(ctx, login, s.config.Payments)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			s.logger.Error().Msgf("Failed to fetch stats from redisPool: %v", err)
			return
		}
		reportedHash, _ := s.redisPool.GetReportedtHashrate(login)
		workers, err := s.redisPool.CollectWorkersStats(ctx, s.hashrateWindow, s.hashrateLargeWindow, login, reportedHash)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			s.logger.Error().Msgf("Failed to fetch stats from redisPool: %v", err)
			return
		}

		for key, value := range workers {
			stats[key] = value
		}
		stats["pageSize"] = s.config.Payments
		stats["minerCharts"], err = s.db.GetMinerCharts(ctx, s.config.MinerChartsNum, s.minerPoolChartIntv, login, ts)

		statsM := s.getStats()
		if stats != nil {
			stats["hashrateTotal"] = statsM["hashrate"]
			stats["minersTotal"] = statsM["minersTotal"]
			stats["poolBalanceOnce"] = statsM["poolBalanceOnce"]
		}

		reply = &Entry{stats: stats, updatedAt: now}
		s.miners[login] = reply
	}

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply.stats)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) AccountExIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	login := strings.ToLower(mux.Vars(r)["login"])
	s.minersMu.Lock()
	defer s.minersMu.Unlock()

	reply, ok := s.miners[login]
	now := util.MakeTimestamp()
	ts := now / 1000
	cacheIntv := int64(s.statsIntv / time.Millisecond)
	// Refresh stats if stale
	if !ok || reply.updatedAt < now-cacheIntv {
		exist, err := s.db.IsMinerExists(ctx, login)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			s.logger.Error().Msgf("Failed to fetch stats from redisPool: %v", err)
			return
		}
		if !exist {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		stats, err := s.redisPool.GetMinerStats(ctx, login, s.config.Payments)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			s.logger.Error().Msgf("Failed to fetch stats from redisPool: %v", err)
			return
		}
		reportedHash, _ := s.redisPool.GetReportedtHashrate(login)
		workers, err := s.redisPool.CollectWorkersStats(ctx, s.hashrateWindow, s.hashrateLargeWindow, login, reportedHash)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			s.logger.Error().Msgf("Failed to fetch stats from redisPool: %v", err)
			return
		}

		for key, value := range workers {
			stats[key] = value
		}
		stats["pageSize"] = s.config.Payments
		stats["minPayout"] = s.config.Threshold
		stats["maxPayout"] = s.config.Threshold * 100
		stats["minerCharts"], err = s.db.GetMinerCharts(ctx, s.config.MinerChartsNum, s.minerPoolChartIntv, login, ts)
		//stats["minerCharts"], err = s.redisPool.GetMinerCharts(s.config.MinerChartsNum, login)
		//stats["paymentCharts"], err = s.redisPool.GetPaymentCharts(login)

		statsM := s.getStats()
		if stats != nil {
			stats["statsm"] = statsM["stats"]
			stats["hashrateTotal"] = statsM["hashrate"]
			stats["minersTotal"] = statsM["minersTotal"]
			stats["poolBalanceOnce"] = statsM["poolBalanceOnce"]
		}

		reply = &Entry{stats: stats, updatedAt: now}
		s.miners[login] = reply
	}

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply.stats)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) PayoutLimitIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	login := strings.ToLower(mux.Vars(r)["login"])
	value := strings.ToLower(mux.Vars(r)["value"])

	if !s.db.UpdatePayoutLimit(ctx, login, value) {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("Failed to UpdatePayoutLimit()")
		return
	}

	reply := make(map[string]interface{})
	reply["msg"] = "success"
	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) GetTokenIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	switch r.Method {
	case "GET":
		http.ServeFile(w, r, "#/login") // todo check later whether it is necessary and secure
		return
	case "POST":
	default:
		fmt.Fprintf(w, "Method not allowed")
		return
	}

	var userToken UserToken
	if err := json.NewDecoder(r.Body).Decode(&userToken); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	var tokenExp = basicTokenExpiration
	if userToken.DevId != "all" {
		if !util.IsValidHexAddress(userToken.DevId) {
			s.logger.Error().Msgf("failed to DevId: %v", userToken.DevId)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	} else {
		tokenExp = unLimitTokenExpiration
	}

	passDb, access, err := s.db.GetAccountPassword(ctx, userToken.Username)
	if err != nil {
		s.logger.Error().Msgf("failed to Connected to db: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !util.CheckPasswordHash(passDb, userToken.Password) {
		s.logger.Error().Msgf("provided password does not match: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		err = json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprint("failed to authorize with provided login and password"),
		})
		if err != nil {
			s.logger.Error().Msgf("failed to write json response")
			return
		}
		return
	}

	// Token Issuance
	token, _ := s.CreateToken(userToken.DevId, access, tokenExp)

	tokenSplit := strings.Split(token, ".")
	if len(tokenSplit) != 3 {
		return
	}

	// Register token as devid in Redis.
	err = s.redisPool.SetToken(util.Join(s.config.Coin, userToken.DevId), tokenSplit[2], tokenExp)
	if err != nil {
		s.logger.Error().Msgf("failed to set token in redis: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		err = json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprint("internal service error"),
		})
		if err != nil {
			s.logger.Error().Msgf("failed to write json response")
			return
		}
	}

	cookie := new(http.Cookie)
	cookie.Name = "access-token"
	cookie.Value = token
	cookie.HttpOnly = true
	cookie.Expires = time.Now().Add(time.Hour * 24)

	http.SetCookie(w, cookie)

	reply := make(map[string]interface{})
	reply["msg"] = "success"
	reply["token"] = token
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) InboundListIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	inboundList, err := s.db.GetIpInboundList(ctx)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("Failed to UpdatePayoutLimit()")
		return
	}

	reply := make(map[string]interface{})
	reply["inbounds"] = inboundList
	reply["msg"] = "success"
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) SaveInboundIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var ipInbound DbIPInbound
	if err := json.NewDecoder(r.Body).Decode(&ipInbound); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// validation data
	if util.StringInSlice(ipInbound.Rule, []string{"allow", "deny"}) == false {
		return
	}

	saveFlag := s.db.SaveIpInbound(ctx, ipInbound.Ip, ipInbound.Rule)

	reply := make(map[string]interface{})
	if saveFlag {
		reply["state"] = "true"
		reply["msg"] = "success"
	} else {
		reply["state"] = "false"
		reply["msg"] = "failed"
	}

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) DelInboundIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var ipInbound DbIPInbound
	if err := json.NewDecoder(r.Body).Decode(&ipInbound); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// validation data

	saveFlag := s.db.DelIpInbound(ctx, ipInbound.Ip)

	reply := make(map[string]interface{})
	if saveFlag {
		reply["state"] = "true"
		reply["msg"] = "success"
	} else {
		reply["state"] = "false"
		reply["msg"] = "failed"
	}

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) DevIdInboundListIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idboundList, err := s.db.GetIdInboundList(ctx)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("Failed to UpdatePayoutLimit()")
		return
	}

	reply := make(map[string]interface{})
	reply["idbounds"] = idboundList
	reply["msg"] = "success"

	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) SaveDevIdInboundIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var ipInbound DbIPInbound
	if err := json.NewDecoder(r.Body).Decode(&ipInbound); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// validation data
	if util.StringInSlice(ipInbound.Rule, []string{"allow", "deny"}) == false {
		return
	}

	saveFlag := s.db.SaveIdInbound(ctx, ipInbound.Ip, ipInbound.Rule)

	reply := make(map[string]interface{})
	if saveFlag {
		reply["state"] = "true"
		reply["msg"] = "success"
	} else {
		reply["state"] = "false"
		reply["msg"] = "failed"
	}

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) DelIDboundIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var idInbound DbIPInbound
	if err := json.NewDecoder(r.Body).Decode(&idInbound); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// validation data

	saveFlag := s.db.DelIdInbound(ctx, idInbound.Ip)

	reply := make(map[string]interface{})
	if saveFlag {
		reply["state"] = "true"
		reply["msg"] = "success"
	} else {
		reply["state"] = "false"
		reply["msg"] = "failed"
	}

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) GetLikeDevSubListIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var devSubList DevSubList
	if err := json.NewDecoder(r.Body).Decode(&devSubList); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	devList, err := s.db.GetLikeMinerSubList(ctx, devSubList.DevId)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("Failed to UpdatePayoutLimit()")
		return
	}

	reply := make(map[string]interface{})
	reply["devlist"] = devList
	reply["msg"] = "success"
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) SaveSubIdIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var devSubList DevSubList
	if err := json.NewDecoder(r.Body).Decode(&devSubList); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	ok := false
	// validation data
	if devSubList.DevId, ok = util.CheckValidHexAddress(devSubList.DevId); !ok {
		s.logger.Error().Msgf("failed to DevId: %v", devSubList.DevId)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if devSubList.SubId, ok = util.CheckValidHexAddress(devSubList.SubId); !ok {
		s.logger.Error().Msgf("failed to SubId: %v", devSubList.SubId)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	lowerDevId := strings.ToLower(devSubList.DevId)
	lowerSubId := strings.ToLower(devSubList.SubId)

	// Get the quantity and set the max value
	devList, err := s.db.GetMinerSubList(ctx, lowerDevId)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("Failed to UpdatePayoutLimit()")
		return
	}

	var (
		devTotalCount = int64(0)
		addCount      = int64(0)
	)

	for _, dev := range devList {
		count := int64(1)
		if dev.Amount > 1 {
			count = dev.Amount
		}

		devTotalCount += count
		if lowerDevId == dev.DevAddr && lowerSubId == dev.SubAddr {
			addCount += count
		}
	}
	amount, _ := strconv.ParseInt(devSubList.Amount, 10, 64)
	addCount += amount
	devTotalCount += amount
	if devTotalCount > 18 {
		s.logger.Error().Msgf("Exceeding max dev count: %v", devTotalCount)
		s.ErrorWrite(w, "Exceeding max dev count")
		return
	}

	err = s.db.SaveSubIdIndex(ctx, lowerDevId, lowerSubId, addCount)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("unable to save sub index: %s", err)
		return
	}
	if devSubList.allowId {
		// Allow ID
		s.db.SaveIdInbound(ctx, lowerDevId, "allow")
	}

	reply := make(map[string]interface{})
	if err == nil {
		reply["state"] = "true"
		reply["msg"] = "success"
	} else {
		reply["state"] = "false"
		reply["msg"] = "failed"
	}

	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) DelSubIdIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var devSubList DevSubList
	if err := json.NewDecoder(r.Body).Decode(&devSubList); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	ok := false
	// validation data
	if devSubList.DevId, ok = util.CheckValidHexAddress(devSubList.DevId); !ok {
		s.logger.Error().Msgf("failed to DevId: %v", devSubList.DevId)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if devSubList.SubId, ok = util.CheckValidHexAddress(devSubList.SubId); !ok {
		s.logger.Error().Msgf("failed to SubId: %v", devSubList.SubId)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	saveFlag := s.db.DelSubIdIndex(ctx, devSubList.DevId, devSubList.SubId)

	reply := make(map[string]interface{})
	if saveFlag {
		reply["state"] = "true"
		reply["msg"] = "success"
	} else {
		reply["state"] = "false"
		reply["msg"] = "failed"
	}

	w.WriteHeader(http.StatusOK)
	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

// SignUpIndex : Sign up
// @Summary      Sign up
// @Description  Register new user
// Tags          User
// @Produce  	 json
// @Param        request body User true "request"
// @Failure      500 {object} string
// @Success      200 {object} string
// @Router       /signup [POST]
func (s *ApiServer) SignUpIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	s.logger.Info().Msgf("Sign up Index")
	var user User

	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	hashedPassword, err := util.HashPassword(user.Password)
	if err != nil {
		s.logger.Error().Msgf("failed to GenerateFromPassword: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	err = s.db.CreateAccount(ctx, user.Username, hashedPassword)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("Failed to UpdatePayoutLimit()")
		return
	}

	reply := make(map[string]interface{})
	reply["msg"] = "success"
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

// SignInIndex : Sign in
// @Summary      Sign in
// @Description  Sign user in
// Tags          User
// @Produce  	 json
// @Param        request body User true "request"
// @Failure      500 {object} string
// @Success      200 {object} string
// @Router       /signin [POST]
func (s *ApiServer) SignInIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	switch r.Method {
	case "GET":
		http.ServeFile(w, r, "#/login")
		return
	case "POST":
	default:
		fmt.Fprintf(w, "Wrong method")
		return
	}

	var user User
	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	passDb, access, err := s.db.GetAccountPassword(ctx, user.Username)
	if err != nil {
		s.logger.Error().Msgf("failed to DB Connected: %v", err)
		fmt.Println(fmt.Sprintf("failed to DB Connected: %v", err))
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !util.CheckPasswordHash(passDb, user.Password) {
		s.logger.Error().Msgf("failed to password is different: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprintf("password is different: %v", err),
		})
		return
	}

	// Token Issuance
	token, _ := s.CreateUserToken(user.Username, access, basicTokenExpiration)
	tokenSplit := strings.Split(token, ".")
	if len(tokenSplit) != 3 {
		return
	}

	// Register token as devid in Redis.
	s.redisPool.SetToken(util.Join(s.config.Coin, user.Username), tokenSplit[2], basicTokenExpiration)

	cookie := new(http.Cookie)
	cookie.Name = "access-token"
	cookie.Value = token
	cookie.HttpOnly = true
	cookie.Expires = time.Now().Add(time.Hour * 24)

	http.SetCookie(w, cookie)

	reply := make(map[string]interface{})
	reply["msg"] = "success"
	reply["token"] = token
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}

func (s *ApiServer) GetAccountListIndex(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	s.logger.Info().Msgf("Get Account List Index")
	var user User

	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		s.logger.Error().Msgf("failed to Decode: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	hashedPassword, err := util.HashPassword(user.Password)
	if err != nil {
		s.logger.Error().Msgf("failed to GenerateFromPassword: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	err = s.db.CreateAccount(ctx, user.Username, hashedPassword)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		s.logger.Error().Msgf("Failed to UpdatePayoutLimit()")
		return
	}

	reply := make(map[string]interface{})
	reply["msg"] = "success"
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(reply)
	if err != nil {
		s.logger.Error().Msgf("Error serializing API response: %s", err)
	}
}
