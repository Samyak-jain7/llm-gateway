package services

type PricingService struct {
	// USD per 1M tokens
	openAI_Input  map[string]float64
	openAI_Output map[string]float64
	anthropic_Input  map[string]float64
	anthropic_Output map[string]float64
}

func NewPricingService() *PricingService {
	return &PricingService{
		openAI_Input: map[string]float64{
			"gpt-4o":              2.50,
			"gpt-4o-mini":         0.15,
			"gpt-4-turbo":         10.00,
			"gpt-3.5-turbo":      0.50,
			"o1":                  15.00,
			"o1-mini":             1.10,
			"o3-mini":             0.55,
		},
		openAI_Output: map[string]float64{
			"gpt-4o":              10.00,
			"gpt-4o-mini":         0.60,
			"gpt-4-turbo":         30.00,
			"gpt-3.5-turbo":      1.50,
			"o1":                  60.00,
			"o1-mini":             3.50,
			"o3-mini":             1.10,
		},
		anthropic_Input: map[string]float64{
			"claude-3-5-sonnet-latest": 3.00,
			"claude-3-5-sonnet-20241022": 3.00,
			"claude-3-opus-20240229":   15.00,
			"claude-3-sonnet-20240229":  3.00,
			"claude-3-haiku-20240307":  0.25,
		},
		anthropic_Output: map[string]float64{
			"claude-3-5-sonnet-latest": 15.00,
			"claude-3-5-sonnet-20241022": 15.00,
			"claude-3-opus-20240229":   75.00,
			"claude-3-sonnet-20240229":  15.00,
			"claude-3-haiku-20240307":   1.25,
		},
	}
}

func (p *PricingService) CostUSD(provider, model string, promptTokens, outputTokens int) float64 {
	var inputRate, outputRate float64

	switch provider {
	case "openai":
		inputRate = p.openAI_Input[model]
		outputRate = p.openAI_Output[model]
		if inputRate == 0 {
			inputRate = 2.50
			outputRate = 10.00
		}
	case "anthropic":
		inputRate = p.anthropic_Input[model]
		outputRate = p.anthropic_Output[model]
		if inputRate == 0 {
			inputRate = 3.00
			outputRate = 15.00
		}
	default:
		inputRate = 2.50
		outputRate = 10.00
	}

	promptCost := (float64(promptTokens) / 1_000_000.0) * inputRate
	outputCost := (float64(outputTokens) / 1_000_000.0) * outputRate
	return promptCost + outputCost
}
