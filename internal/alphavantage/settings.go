package alphavantage

type Settings struct {
	APIKey  string `env:"API_KEY"`
	BaseURL string `default:"https://www.alphavantage.co" env:"BASE_URL"`
}
