//go:build !windows

package windowhost

import (
	"context"
	"errors"
	"time"
)

const Supported = false

type Host struct{}

func New(string) *Host { return &Host{} }
func (*Host) Attach(context.Context, int) error {
	return errors.New("当前平台不支持灵动岛控制窗")
}
func (*Host) Focus()             {}
func (*Host) Release()           {}
func (*Host) Dock(bool)          {}
func (*Host) RefreshDock()       {}
func (*Host) BeginDrag()         {}
func (*Host) MoveDrag()          {}
func (*Host) EndDrag()           {}
func (*Host) AutoHide(time.Time) {}
func (*Host) Hidden() bool       { return false }
func (*Host) ScreenOff(bool) error {
	return errors.New("当前平台不支持隐私模式快捷键")
}
