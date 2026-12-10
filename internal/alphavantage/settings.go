package alphavantage

type Settings struct {
	BaseURL string `default:"https://www.alphavantage.co" env:"BASE_URL"`
	APIKey  string `env:"API_KEY"`
}
