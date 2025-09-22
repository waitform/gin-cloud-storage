package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"

	"gin-cloud-storage/configs"
)

var (
	logger *zap.Logger
	sugar  *zap.SugaredLogger
)

// InitLogger 初始化Zap日志记录器
func InitLogger() error {
	// 获取配置
	cfg := configs.GetConfig()
	
	// 确保日志目录存在
	logDir := cfg.Log.Path
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return err
	}

	// 创建带日期的文件名
	currentDate := time.Now().Format("2006-01-02")
	logFile := filepath.Join(logDir, fmt.Sprintf("app-%s.log", currentDate))
	
	// 配置日志轮转
	lumberjackLogger := &lumberjack.Logger{
		Filename:   logFile,
		MaxSize:    10, // 每个日志文件最大10MB
		MaxAge:     7,  // 保留7天
		MaxBackups: 3,  // 最多保留3个备份
		LocalTime:  true,
		Compress:   true, // 压缩旧日志
	}

	// 创建编码器配置
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:        "time",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		MessageKey:     "msg",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.ISO8601TimeEncoder,
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}

	// 创建不同输出的core
	consoleEncoder := zapcore.NewConsoleEncoder(encoderConfig)
	fileEncoder := zapcore.NewJSONEncoder(encoderConfig)

	// 设置日志级别
	logLevel := parseLogLevel(cfg.Log.Level)

	// 创建core
	consoleCore := zapcore.NewCore(consoleEncoder, zapcore.AddSync(os.Stdout), logLevel)
	fileCore := zapcore.NewCore(fileEncoder, zapcore.AddSync(lumberjackLogger), logLevel)

	// 创建tee core
	core := zapcore.NewTee(consoleCore, fileCore)

	// 创建logger
	logger = zap.New(core, zap.AddCaller(), zap.AddStacktrace(zap.ErrorLevel))
	sugar = logger.Sugar()

	return nil
}

// parseLogLevel 解析日志级别字符串
func parseLogLevel(level string) zapcore.Level {
	switch level {
	case "DEBUG":
		return zap.DebugLevel
	case "INFO":
		return zap.InfoLevel
	case "WARN":
		return zap.WarnLevel
	case "ERROR":
		return zap.ErrorLevel
	default:
		return zap.InfoLevel
	}
}

// CloseLogger 关闭日志记录器
func CloseLogger() {
	if logger != nil {
		logger.Sync()
	}
}

// Debug 记录调试日志
func Debug(format string, v ...interface{}) {
	if sugar != nil {
		sugar.Debugf(format, v...)
	}
}

// Info 记录信息日志
func Info(format string, v ...interface{}) {
	if sugar != nil {
		sugar.Infof(format, v...)
	}
}

// Warn 记录警告日志
func Warn(format string, v ...interface{}) {
	if sugar != nil {
		sugar.Warnf(format, v...)
	}
}

// Error 记录错误日志
func Error(format string, v ...interface{}) {
	if sugar != nil {
		sugar.Errorf(format, v...)
	}
}
