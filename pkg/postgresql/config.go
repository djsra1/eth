package postgresql

// Database config
type Database struct {
	Endpoint string `json:"host"`
	UserName string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	Port     int    `json:"port"`
	PoolSize int    `json:"poolSize"`
	SSLMode  string `json:"sslMode"`

	Coin      string `json:"coin"`
	Threshold int64  `json:"threshold"`
}
