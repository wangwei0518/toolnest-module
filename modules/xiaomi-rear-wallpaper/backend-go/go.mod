module github.com/wangwei0518/toolnest-module/xiaomi-rear-wallpaper

go 1.27.4

require github.com/wangwei0518/toolnest-module/sdk/ai v0.0.0

replace github.com/wangwei0518/toolnest-module/sdk/ai => ../../../sdk/ai

require (
	github.com/gen2brain/webp v0.6.4
	golang.org/x/image v0.38.0
)

require github.com/ebitengine/purego v0.10.1 // indirect
