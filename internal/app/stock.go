package app

import (
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/github"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/installer"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/stock"
)

// NewStockInstaller wires the existing release, transfer and installation adapters.
func NewStockInstaller(token string, rateLimit int64) *stock.Handler {
	return stock.NewHandler(github.NewClient(token), filesystem.NewStorage(rateLimit), installer.NewAdapter())
}
