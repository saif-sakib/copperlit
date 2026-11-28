//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

type DesktopCall struct {
	Method string
	Args   []json.RawMessage
}

type WindowBoot struct {
	DataDir   string
	Theme     string
	Placement WindowPlacement
	Mini      bool
	View      json.RawMessage
}

type desktopCore struct {
	app     *App
	methods map[string]any
	boot    WindowBoot
	idle    func()
}

func (c *desktopCore) Boot(_ struct{}, result *WindowBoot) error {
	*result = c.boot
	return nil
}

func (c *desktopCore) Close(_ struct{}, _ *struct{}) error {
	if !c.app.beforeClose(nil) {
		go c.app.QuitApp()
	}
	return nil
}

func (c *desktopCore) WindowIdle(_ struct{}, _ *struct{}) error {
	if c.idle != nil {
		c.idle()
	}
	return nil
}

func (c *desktopCore) Call(request DesktopCall, result *json.RawMessage) error {
	if c.app.isQuitting() {
		return errors.New("application is closing")
	}
	handler, ok := c.methods[request.Method]
	if !ok {
		return errors.New("unknown desktop method")
	}
	method := reflect.ValueOf(handler)
	signature := method.Type()
	if len(request.Args) != signature.NumIn() {
		return errors.New("incorrect number of arguments")
	}
	args := make([]reflect.Value, len(request.Args))
	for i, data := range request.Args {
		value := reflect.New(signature.In(i))
		if err := json.Unmarshal(data, value.Interface()); err != nil {
			return fmt.Errorf("invalid argument %d: %w", i+1, err)
		}
		args[i] = value.Elem()
	}
	values := method.Call(args)
	if len(values) != 0 && values[len(values)-1].Type() == reflect.TypeFor[error]() {
		last := values[len(values)-1]
		if !last.IsNil() {
			return last.Interface().(error)
		}
		values = values[:len(values)-1]
	}
	var value any
	if len(values) != 0 {
		value = values[0].Interface()
	}
	data, err := json.Marshal(value)
	*result = data
	return err
}

// Only the calls used by the trusted desktop client cross the inherited socket.
// The LAN API keeps its existing routes and authentication.
func desktopMethods(a *App) map[string]any {
	return map[string]any{
		"GetBootstrap":            a.GetBootstrap,
		"GetWorkspace":            a.GetWorkspace,
		"GetDashboardStats":       a.GetDashboardStats,
		"GetRoutineDay":           a.GetRoutineDay,
		"SaveRoutineGoal":         a.SaveRoutineGoal,
		"RemoveRoutineGoal":       a.RemoveRoutineGoal,
		"SetRoutineCheckIn":       a.SetRoutineCheckIn,
		"SetRoutineMinimumDay":    a.SetRoutineMinimumDay,
		"StartRoutineFocus":       a.StartRoutineFocus,
		"SyncNow":                 a.SyncNow,
		"Replan":                  a.Replan,
		"UpdateProblemStatus":     a.UpdateProblemStatus,
		"UpdateProblemDetails":    a.UpdateProblemDetails,
		"AddManualProblem":        a.AddManualProblem,
		"DeleteProblem":           a.DeleteProblem,
		"GetTimerSnapshot":        a.GetTimerSnapshot,
		"TimerSelect":             a.TimerSelect,
		"TimerSelectTopic":        a.TimerSelectTopic,
		"TimerToggle":             a.TimerToggle,
		"TimerReset":              a.TimerReset,
		"TimerSetMode":            a.TimerSetMode,
		"TimerSetLimit":           a.TimerSetLimit,
		"TimerSaveCurrent":        a.TimerSaveCurrent,
		"ListStudyTopics":         a.ListStudyTopics,
		"CreateStudyTopic":        a.CreateStudyTopic,
		"UpdateStudyTopic":        a.UpdateStudyTopic,
		"DeleteStudyTopic":        a.DeleteStudyTopic,
		"LogManualStudySession":   a.LogManualStudySession,
		"DeleteStudySession":      a.DeleteStudySession,
		"ListRecentStudySessions": a.ListRecentStudySessions,
		"GetSettings":             a.GetSettings,
		"SaveSettings":            a.SaveSettings,
		"GetRemoteStatus":         a.GetRemoteStatus,
		"SetRemoteConfig":         a.SetRemoteConfig,
		"RegenerateRemoteToken":   a.RegenerateRemoteToken,
		"GetCloudSyncStatus":      a.GetCloudSyncStatus,
		"ConnectCloudSync":        a.ConnectCloudSync,
		"DisconnectCloudSync":     a.DisconnectCloudSync,
		"SyncCloudNow":            a.SyncCloudNow,
		"UpdateCloudPWAURL":       a.UpdateCloudPWAURL,
		"ConnectVjudge":           a.ConnectVjudge,
		"DisconnectVjudge":        a.DisconnectVjudge,
		"HideToTray":              a.HideToTray,
		"EnterMiniMode":           a.EnterMiniMode,
		"ExitMiniMode":            a.ExitMiniMode,
		"OpenExternalURL":         a.OpenExternalURL,
		"SendNotification":        a.SendNotification,
		"ExportBackupJSON":        a.ExportBackupJSON,
		"ImportBackupJSON":        a.ImportBackupJSON,
		"ExportProblemsCSV":       a.ExportProblemsCSV,
		"ImportProblemsCSV":       a.ImportProblemsCSV,
		"OpenDataFolder":          a.OpenDataFolder,
	}
}
