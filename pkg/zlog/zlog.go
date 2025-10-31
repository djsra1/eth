package zlog

import (
	"github.com/rs/zerolog"
	"os"
)

func InitLogger() *zerolog.Logger {
	//err := os.MkdirAll("logs", 0755)
	//var logFile *os.File

	//if err != nil || os.IsExist(err) {
	//	panic("can't create log dir. no configured logging to files")
	//} else {
	//logFile, err = os.OpenFile("logs/zlog.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0660)
	//if err != nil {
	//	panic(fmt.Sprintf("[Error]: %s", err))
	//}
	//}
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()

	return &logger
}
