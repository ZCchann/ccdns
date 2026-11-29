package logger

import (
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

type Options struct {
	Mode  string
	Level string
	Path  string
	Name  string
}

var logging = new(zap.SugaredLogger)

func NewLogger(o *Options) error {
	var (
		logger *zap.Logger
		err    error
	)

	switch o.Mode {
	case "prod", "PROD":
		if o.Path == "" {
			o.Path = "./logs"
		}
		if o.Name == "" {
			path, _ := os.Executable()
			_, exec := filepath.Split(path)
			o.Name = exec
		}

		// 日志文件路径
		infoFile := filepath.Join(o.Path, o.Name+"_info.log")
		errFile := filepath.Join(o.Path, o.Name+"_error.log")

		infoWriter := zapcore.AddSync(&lumberjack.Logger{
			Filename:   infoFile,
			MaxSize:    100,
			MaxBackups: 10,
			LocalTime:  true,
			Compress:   true,
		})
		errWriter := zapcore.AddSync(&lumberjack.Logger{
			Filename:   errFile,
			MaxSize:    100,
			MaxBackups: 10,
			LocalTime:  true,
			Compress:   true,
		})

		encoderCfg := zap.NewProductionEncoderConfig()
		encoderCfg.EncodeTime = zapcore.ISO8601TimeEncoder

		// 根据等级拆分
		infoLevel := zap.LevelEnablerFunc(func(lvl zapcore.Level) bool {
			return lvl >= zapcore.InfoLevel && lvl < zapcore.ErrorLevel
		})
		errorLevel := zap.LevelEnablerFunc(func(lvl zapcore.Level) bool {
			return lvl >= zapcore.ErrorLevel
		})

		core := zapcore.NewTee(
			zapcore.NewCore(zapcore.NewJSONEncoder(encoderCfg), infoWriter, infoLevel),
			zapcore.NewCore(zapcore.NewJSONEncoder(encoderCfg), errWriter, errorLevel),
		)

		logger = zap.New(core, zap.AddCaller(), zap.AddCallerSkip(1))

	default:
		logger, err = zap.NewDevelopment(zap.AddCallerSkip(1))
		if err != nil {
			return err
		}
	}

	logging = logger.Sugar()
	return nil
}

func Debug(args ...interface{}) {
	logging.Debug(args...)
}
func Debugw(msg string, keysAndValues ...interface{}) {
	logging.Debugw(msg, keysAndValues...)
}

func Info(args ...interface{}) {
	logging.Info(args...)
}
func Infow(msg string, keysAndValues ...interface{}) {
	logging.Infow(msg, keysAndValues...)
}

func Warn(args ...interface{}) {
	logging.Warn(args...)
}
func Warnw(msg string, keysAndValues ...interface{}) {
	logging.Warnw(msg, keysAndValues...)
}

func Error(args ...interface{}) {
	logging.Error(args...)
}
func Errorw(msg string, keysAndValues ...interface{}) {
	logging.Errorw(msg, keysAndValues...)
}

func Fatal(args ...interface{}) {
	logging.Fatal(args...)
}
