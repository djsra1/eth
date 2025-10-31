package api

import (
	"context"
	"fmt"
	"github.com/golang-jwt/jwt"
	"github.com/gorilla/mux"
	"gitlab.com/medevops/eth-pool/util"
	"log"
	"net/http"
	"strings"
	"time"
)

func (s *ApiServer) VerifyToken(accessToken string) (*jwt.Token, error) {
	token, err := jwt.Parse(accessToken, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.config.AccessSecret), nil
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

func (s *ApiServer) TokenValid(accessToken string) (*jwt.Token, error) {
	token, err := s.VerifyToken(accessToken)
	if err != nil {
		return nil, err
	}
	if _, ok := token.Claims.(jwt.Claims); !ok && !token.Valid {
		return nil, err
	}
	return token, nil
}

func (s *ApiServer) authenticationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		//token := r.Header.Get("access-token")

		requestURL := strings.Split(r.RequestURI, "/")
		if len(requestURL) > 1 {
			switch requestURL[1] {
			case "signin", "token":
				next.ServeHTTP(w, r)
				return
			}
			passed, errStr := s.CheckJwtToken(r, requestURL[1])
			if !passed {
				s.ServerError(w, r, errStr)
				return
			}
		} else {
			s.ServerError(w, r, "nothing page URI")
			return
		}

		origin := r.Header.Get("Origin")
		if origin == "" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *ApiServer) CheckJwtToken(r *http.Request, requestURI string) (bool, string) {
	idToken := r.Header.Get("API_KEY")
	if idToken == "" {
		cookie, _ := r.Cookie("access-token")
		if cookie == nil || len(cookie.Value) <= 0 {
			return false, "unauthorized: non cookie"
		}
		idToken = cookie.Value
	}

	token, err := s.TokenValid(idToken)
	if err != nil {
		return false, "unauthorized: " + err.Error()
	}

	access, ok := token.Claims.(jwt.MapClaims)["access"]
	if !ok {
		return false, "unauthorized: nothing access"
	}

	var login string

	if devId, ok := token.Claims.(jwt.MapClaims)["DevId"]; ok {
		if access != "user" {
			return false, "unauthorized: non argument"
		}

		r.Header.Set("DevId", devId.(string))

		login = strings.ToLower(mux.Vars(r)["login"])
		if devId.(string) != "all" {
			lowerDevId := strings.ToLower(devId.(string)) // case-insensitive
			if login != lowerDevId {
				return false, "unauthorized: diff argument"
			}
		} else {
			login = devId.(string)
		}
	} else {
		if access != "all" {
			return false, "unauthorized: non argument"
		}

		login, _ = token.Claims.(jwt.MapClaims)["user_id"].(string)
	}

	accessFlag := false
	if access, ok := token.Claims.(jwt.MapClaims)["access"]; ok {
		accesURI := strings.Split(access.(string), ",")
		for _, uri := range accesURI {
			if uri == requestURI || uri == "all" {
				accessFlag = true
				break
			}
		}
		if accessFlag == false {
			return false, "unauthorized: Invalid Access"
		}
	} else {
		return false, "unauthorized: Invalid Claims"
	}
	accessSign, err := s.redisPool.GetToken(util.Join(s.config.Coin, login))
	if err != nil {
		return false, "unauthorized: Invalid login"
	}
	if strings.Compare(accessSign, token.Signature) != 0 {
		return false, "unauthorized: Invalid sign"
	}
	return true, ""
}

func (s *ApiServer) purgeStale() {
	start := time.Now()
	total, err := s.redisPool.FlushStaleStats(s.hashrateWindow, s.hashrateLargeWindow)
	if err != nil {
		s.logger.Error().Msgf("Failed to purge stale data from redisPool:", err)
	} else {
		s.logger.Info().Msgf("Purged stale stats from redisPool, %v shares affected, elapsed time %v", total, time.Since(start))
	}
}

func (s *ApiServer) collectStats(ctx context.Context) {
	start := time.Now()
	stats, err := s.redisPool.CollectStats(ctx, s.hashrateWindow, s.config.Blocks, s.config.Payments)
	if err != nil {
		s.logger.Error().Msgf("Failed to fetch stats from redisPool: %v", err)
		return
	}
	if len(s.config.LuckWindow) > 0 {
		stats["luck"], err = s.redisPool.CollectLuckStats(ctx, s.config.LuckWindow)
		if err != nil {
			s.logger.Error().Msgf("Failed to fetch luck stats from redisPool: %v", err)
			return
		}
	}

	currentHeight, _ := s.redisPool.GetNodeHeight(s.config.Name)
	stats["poolCharts"], err = s.redisPool.GetPoolCharts(s.config.PoolChartsNum)
	sqlCount := int64(0)
	depth := s.config.Depth * 2
	minHeight := currentHeight - depth - 100
	stats["poolBalanceOnce"], sqlCount, err = s.db.GetPoolBalanceByOnce(ctx, currentHeight-depth, minHeight, s.config.Coin)
	if err != nil {
		s.logger.Error().Msgf("unable to get pool balance: %s", err)
		return
	}

	s.stats.Store(stats)

	s.logger.Info().Msgf("Stats collection finished %s poolEarnPerDay(%v,%v,%v,%v)", time.Since(start), stats["poolBalanceOnce"], sqlCount, minHeight, currentHeight-depth)
}

func (s *ApiServer) getStats() map[string]interface{} {
	stats := s.stats.Load()
	if stats != nil {
		return stats.(map[string]interface{})
	}
	return nil
}

func (s *ApiServer) collectPoolCharts() {
	ts := util.MakeTimestamp() / 1000
	now := time.Now()
	year, month, day := now.Date()
	hour, min, _ := now.Clock()
	t2 := fmt.Sprintf("%d-%02d-%02d %02d_%02d", year, month, day, hour, min)
	stats := s.getStats()
	hash := fmt.Sprint(stats["hashrate"])
	log.Println("Pool Hash is ", ts, t2, hash)
	err := s.redisPool.WritePoolCharts(ts, t2, hash)
	if err != nil {
		log.Printf("Failed to fetch pool charts from redisPool: %v", err)
		return
	}
}

func (s *ApiServer) collectMinerCharts(ctx context.Context, login string, hash int64, largeHash int64, workerOnline int64, share int64, report int64) {
	ts := util.MakeTimestamp() / 1000
	now := time.Now()
	year, month, day := now.Date()
	hour, min, _ := now.Clock()
	t2 := fmt.Sprintf("%d-%02d-%02d %02d_%02d", year, month, day, hour, min)

	log.Println("Miner "+login+" Hash is", ts, t2, hash, largeHash, share, report)
	err := s.db.WriteMinerCharts(ctx, ts, t2, login, hash, largeHash, workerOnline, share, report)
	// err := s.redisPool.WriteMinerCharts(ts, t2, login, hash, largeHash, workerOnline, share, report)
	if err != nil {
		log.Printf("Failed to fetch miner %v charts from redisPool: %v", login, err)
	}
}

func (s *ApiServer) CreateToken(devId, access string, expirationMin int64) (string, error) {
	var err error
	//Creating Access Token
	atClaims := jwt.MapClaims{}
	atClaims["authorized"] = true
	atClaims["DevId"] = devId
	atClaims["access"] = access
	atClaims["exp"] = time.Now().Add(time.Minute * time.Duration(expirationMin)).Unix()
	at := jwt.NewWithClaims(jwt.SigningMethodHS256, atClaims)
	token, err := at.SignedString([]byte(s.config.AccessSecret))
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *ApiServer) CreateUserToken(id, access string, expirationMin int64) (string, error) {
	var err error
	//Creating Access Token
	atClaims := jwt.MapClaims{}
	atClaims["authorized"] = true
	atClaims["user_id"] = id
	atClaims["access"] = access
	atClaims["exp"] = time.Now().Add(time.Minute * time.Duration(expirationMin)).Unix()
	at := jwt.NewWithClaims(jwt.SigningMethodHS256, atClaims)
	token, err := at.SignedString([]byte(s.config.AccessSecret))
	if err != nil {
		return "", err
	}
	return token, nil
}
