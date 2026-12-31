module toolnest.local/receipt-printer

go 1.27.4

require (
	github.com/wangwei0518/toolnest-module/sdk/ai v0.0.0
	golang.org/x/image v0.38.0
)

require golang.org/x/text v0.35.0 // indirect

replace github.com/wangwei0518/toolnest-module/sdk/ai => ../../../sdk/ai
