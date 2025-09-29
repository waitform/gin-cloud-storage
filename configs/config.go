package configs

import (
	"log"
	"os"

	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig   `mapstructure:"server"`
	Database DatabaseConfig `mapstructure:"database"`
	Storage  StorageConfig  `mapstructure:"storage"`
	Log      LogConfig      `mapstructure:"log"`
	Redis    RedisConfig    `mapstructure:"redis"`
}

type ServerConfig struct {
	Port string `mapstructure:"port"`
	Mode string `mapstructure:"mode"`
}

type DatabaseConfig struct {
	DSN  string `mapstructure:"dsn"`
	Type string `mapstructure:"type"`
}

type StorageConfig struct {
	UploadPath     string `mapstructure:"upload_path"`
	UserDirPattern string `mapstructure:"user_dir_pattern"`
	DefaultQuota   string `mapstructure:"default_quota"` // 修改为string以匹配配置文件中的字符串值
	ChunkSize      int64  `mapstructure:"chunk_size"`    // 分片大小配置，默认为1MB
}

type LogConfig struct {
	Level string `mapstructure:"level"`
	Path  string `mapstructure:"path"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

var config *Config

// LoadConfig 加载配置文件
func LoadConfig() (*Config, error) {
	// 根据环境变量决定加载哪个配置文件
	configEnv := os.Getenv("CONFIG_ENV")
	if configEnv == "docker" {
		viper.SetConfigName("config.docker")
	} else {
		viper.SetConfigName("config")
	}

	viper.SetConfigType("yaml")
	// 只从 ./configs 目录加载
	viper.AddConfigPath("./configs")

	// 设置默认值 (移除SQLite, 只保留MySQL相关默认值)
	viper.SetDefault("server.port", ":8080")
	viper.SetDefault("server.mode", "debug")
	viper.SetDefault("database.type", "mysql") // 默认数据库类型为 mysql
	viper.SetDefault("storage.upload_path", "uploads")
	viper.SetDefault("storage.user_dir_pattern", "user_%d")
	viper.SetDefault("storage.default_quota", "1073741824") // 1GB, 作为字符串
	viper.SetDefault("storage.chunk_size", 1024*1024)        // 默认分片大小为1MB
	viper.SetDefault("log.level", "INFO")
	viper.SetDefault("log.path", "logs")
	viper.SetDefault("redis.addr", "") // 默认不启用Redis
	viper.SetDefault("redis.password", "")
	viper.SetDefault("redis.db", 0)

	// 读取配置文件
	if err := viper.ReadInConfig(); err != nil {
		return nil, err
	}

	// 解析配置到结构体
	config = &Config{}
	if err := viper.Unmarshal(config); err != nil {
		return nil, err
	}

	return config, nil
}

// GetConfig 获取配置实例
func GetConfig() *Config {
	if config == nil {
		var err error
		config, err = LoadConfig()
		if err != nil {
			log.Fatalf("Failed to load config: %v", err)
		}
	}
	return config
}