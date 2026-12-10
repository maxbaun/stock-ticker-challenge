package alphavantage

import "stock-ticker-challenge/internal/httpretry"

type Settings struct {
	BaseURL string             `default:"https://www.alphavantage.co" env:"BASE_URL"`
	APIKey  string             `env:"API_KEY"`
	Retry   httpretry.Settings `envPrefix:"RETRY_"`
}
