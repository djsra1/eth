package api

type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type UserToken struct {
	Username string `json:"username"`
	Password string `json:"password"`
	DevId    string `json:"devid"`
}

type DbIPInbound struct {
	Ip   string `json:"ip"`
	Rule string `json:"rule"`
	Desc string `json:"desc"`
}

type DevSubList struct {
	DevId   string `json:"devid"`
	SubId   string `json:"subid"`
	Amount  string `json:"amount"`
	allowId bool   `json:"allowid"`
}
