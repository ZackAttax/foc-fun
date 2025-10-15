package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type ApiConfig struct {
	Host         string   `yaml:"Host"`
	Port         int      `yaml:"Port"`
	AllowOrigins []string `yaml:"AllowOrigins"`
	AllowMethods []string `yaml:"AllowMethods"`
	AllowHeaders []string `yaml:"AllowHeaders"`
	Production   bool     `yaml:"Production"`
	Admin        bool     `yaml:"Admin"`
}

type ConsumerConfig struct {
	Host string `yaml:"Host"`
	Port int    `yaml:"Port"`
}

type PostgresConfig struct {
	Host string `yaml:"Host"`
	Port int    `yaml:"Port"`
	User string `yaml:"User"`
	Name string `yaml:"Name"`
}

type RewardConfig struct {
	NonceSecretKey     string `yaml:"NonceSecretKey"`
	NonceTTLMinutes    int    `yaml:"NonceTTLMinutes"`
	MaxClaimsPerDevice int    `yaml:"MaxClaimsPerDevice"`
}

type PlayIntegrityConfig struct {
	PackageName        string `yaml:"PackageName"`
	ServiceAccountKey  string `yaml:"ServiceAccountKey"`
	EnableDeviceRecall bool   `yaml:"EnableDeviceRecall"`
	ClaimedRewardBit   int    `yaml:"ClaimedRewardBit"`
	ManualAbuseFlagBit int    `yaml:"ManualAbuseFlagBit"`
	CoolDownActiveBit  int    `yaml:"CoolDownActiveBit"`
}

type Config struct {
	Api           ApiConfig           `yaml:"Api"`
	Consumer      ConsumerConfig      `yaml:"Consumer"`
	Postgres      PostgresConfig      `yaml:"Postgres"`
	Reward        RewardConfig        `yaml:"Reward"`
	PlayIntegrity PlayIntegrityConfig `yaml:"PlayIntegrity"`
}

var Conf *Config

func InitConfig() {
	configPath, ok := os.LookupEnv("CONFIG_PATH")
	if !ok {
		configPath = "configs/config.yaml"
		fmt.Println("CONFIG_PATH not set, using default config.yaml")
	}

	yamlFile, err := os.ReadFile(configPath)
	if err != nil {
		fmt.Println("Error reading config file: ", err)
		os.Exit(1)
	}

	err = yaml.Unmarshal(yamlFile, &Conf)
	if err != nil {
		fmt.Println("Error parsing config file: ", err)
		os.Exit(1)
	}
}
