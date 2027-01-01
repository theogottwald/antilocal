//go:build !windows

package main

import "context"

func startTrayIcon(context.Context, string, func()) {}
