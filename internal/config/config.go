package config

import (
	"reflect"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

type Config struct {
	Helpdesk  HelpdeskConfig `mapstructure:"helpdesk"`
	Database  DatabaseConfig `mapstructure:"database"`
	Mail      MailConfig     `mapstructure:"mail"`
	Server    ServerConfig   `mapstructure:"server"`
	LogConfig LogConfig      `mapstructure:"log"`
	RunConfig RunConfig      `mapstructure:"run"`
	Token     TokenConfig    `mapstructure:"token"`
}

type TokenConfig struct {
	Path string `mapstructure:"path"`
	Name string `mapstructure:"name"`
}

type RunConfig struct {
	Timeout  time.Duration `mapstructure:"timeout"`
	CountRun int           `mapstructure:"count_run"`
	Closed   bool          `mapstructure:"closed"`
}

type LogConfig struct {
	Level      string `mapstructure:"level"`
	Path       string `mapstructure:"path"`
	MaxSize    int    `mapstructure:"max_size"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"`
	Compress   bool   `mapstructure:"compress"`
	LogType    string `mapstructure:"log_type"`
	LogOutput  string `mapstructure:"log_output"`
}

type HelpdeskConfig struct {
	// Gmail OAuth2 (legacy)
	ClientID            string   `mapstructure:"client_id"`
	ProjectID           string   `mapstructure:"project_id"`
	AuthURL             string   `mapstructure:"auth_url"`
	TokenURL            string   `mapstructure:"token_url"`
	AuthProvider        string   `mapstructure:"auth_provider"`
	ClientSecret        string   `mapstructure:"client_secret"`
	RedirectURLs        []string `mapstructure:"redirect_urls"`
	ForceReauthenticate bool     `mapstructure:"force_reauthenticate"`
	ExpectedEmail       string   `mapstructure:"expected_email"`

	// Mail provider selection
	MailProvider string `mapstructure:"mail_provider"` // "gmail" or "imap"

	// IMAP configuration
	ImapServer   string `mapstructure:"imap_server"`   // e.g., "imap.gmail.com:993"
	ImapUsername string `mapstructure:"imap_username"` // email or username
	ImapPassword string `mapstructure:"imap_password"` // app password or regular password
	ImapUseTLS   bool   `mapstructure:"imap_use_tls"`  // default true for security
	ImapInsecure bool   `mapstructure:"imap_insecure"` // skip certificate validation (dev only)

	// Mail processing
	MaxMailsToProcess int    `mapstructure:"max_mails_to_process"`
	MaxMailAgeHours   int    `mapstructure:"max_mail_age_hours"`
	MailFolder        string `mapstructure:"mail_folder"` // IMAP folder, default "INBOX"

	// Forwarding
	ForwardEndpoint string `mapstructure:"forward_endpoint"`
}

type DatabaseConfig struct {
	Connection string `mapstructure:"connection"`
}

type MailConfig struct {
	GmailQuery      string `mapstructure:"gmail_query"`
	CredentialsFile string `mapstructure:"credentials_file"`
	FilePath        string `mapstructure:"file_path"`
	ReadMail        string `mapstructure:"read_mail"`
	SendChat        string `mapstructure:"send_chat"`
	PollInterval    string `mapstructure:"poll_interval"`
}

type ServerConfig struct {
	Port string `mapstructure:"port"`
}

const (
	ConfigFileName       = "config"
	ConfigFileType       = "yaml"
	DockerConfigPath     = "/app/configs"
	CurrentDirConfigPath = "."
	ConfigsDirConfigPath = "./configs"
	ProjectConfigPath    = "../../configs" // For running from internal/config package
)

func stringToTimeHookFunc() mapstructure.DecodeHookFunc {
	return func(
		f reflect.Type,
		t reflect.Type,
		data interface{}) (interface{}, error) {
		if t != reflect.TypeOf(time.Time{}) {
			return data, nil
		}
		if f.Kind() != reflect.String {
			return data, nil
		}
		return time.Parse(time.RFC3339Nano, data.(string))
	}
}

func LoadConfig() (*Config, error) {
	viper.AddConfigPath(DockerConfigPath)
	viper.AddConfigPath(ProjectConfigPath)
	viper.AddConfigPath(ConfigsDirConfigPath)
	viper.AddConfigPath(CurrentDirConfigPath)
	viper.SetConfigName(ConfigFileName)
	viper.SetConfigType(ConfigFileType)

	if err := viper.ReadInConfig(); err != nil {
		return nil, err
	}

	var config Config
	decodeHook := mapstructure.ComposeDecodeHookFunc(
		stringToTimeHookFunc(),
		mapstructure.StringToTimeDurationHookFunc(),
	)
	if err := viper.Unmarshal(&config, viper.DecodeHook(decodeHook)); err != nil {
		return nil, err
	}
	return &config, nil
}
