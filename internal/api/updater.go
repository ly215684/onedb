package api

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/ly215684/onedb/internal/model"
)

// UpdateChanged 向前端广播自动更新状态变化。
var UpdateChanged = mygo.NewEvent[model.UpdateState]("update-changed")

// UpdaterService 基于 MyGo 签名更新实现自动更新。
type UpdaterService struct {
	mu     sync.Mutex
	state  model.UpdateState
	update *mygo.Update
}

func currentVersion() string {
	return mygo.App.Version()
}

func (s *UpdaterService) setState(state model.UpdateState) model.UpdateState {
	state.CurrentVersion = currentVersion()
	s.mu.Lock()
	s.state = state
	s.mu.Unlock()
	_ = UpdateChanged.Broadcast(state)
	return state
}

// State 返回当前更新状态快照。
func (s *UpdaterService) State(ctx context.Context) (model.UpdateState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.state
	if state.CurrentVersion == "" {
		state.CurrentVersion = currentVersion()
	}
	return state, nil
}

// Check 检查是否有新版本。
func (s *UpdaterService) Check(ctx context.Context) (model.UpdateState, error) {
	if !mygo.Updater.Enabled() {
		return s.setState(model.UpdateState{Status: model.UpdateError, Error: "dev-mode"}), nil
	}
	s.setState(model.UpdateState{Status: model.UpdateChecking})
	update, err := mygo.Updater.Check(ctx)
	if err != nil {
		return s.setState(model.UpdateState{Status: model.UpdateError, Error: err.Error()}), nil
	}
	if update == nil {
		return s.setState(model.UpdateState{Status: model.UpdateNotAvailable}), nil
	}
	s.mu.Lock()
	s.update = update
	s.mu.Unlock()
	return s.setState(model.UpdateState{
		Status:        model.UpdateAvailable,
		LatestVersion: update.Version,
		ReleaseDate:   update.Date.Format(time.RFC3339),
		ReleaseNotes:  update.Notes,
	}), nil
}

// Download 下载并安装更新包，进度通过事件推送。
func (s *UpdaterService) Download(ctx context.Context) (model.UpdateState, error) {
	if !mygo.Updater.Enabled() {
		return s.setState(model.UpdateState{Status: model.UpdateError, Error: "dev-mode"}), nil
	}

	s.mu.Lock()
	update := s.update
	s.mu.Unlock()

	if update == nil {
		found, err := mygo.Updater.Check(ctx)
		if err != nil {
			return s.setState(model.UpdateState{Status: model.UpdateError, Error: err.Error()}), nil
		}
		if found == nil {
			return s.setState(model.UpdateState{Status: model.UpdateNotAvailable}), nil
		}
		update = found
		s.mu.Lock()
		s.update = update
		s.mu.Unlock()
	}

	s.setState(model.UpdateState{Status: model.UpdateDownloading, LatestVersion: update.Version})

	lastTick := time.Now()
	var lastBytes int64
	installErr := update.Install(ctx, func(downloaded, total int64) {
		percent := 0.0
		if total > 0 {
			percent = float64(downloaded) / float64(total) * 100
		}
		elapsed := time.Since(lastTick).Seconds()
		bytesPerSecond := 0.0
		if elapsed > 0 {
			bytesPerSecond = float64(downloaded-lastBytes) / elapsed
		}
		lastTick = time.Now()
		lastBytes = downloaded
		s.setState(model.UpdateState{
			Status:         model.UpdateDownloading,
			LatestVersion:  update.Version,
			Percent:        percent,
			Transferred:    downloaded,
			Total:          total,
			BytesPerSecond: bytesPerSecond,
		})
	})
	if installErr != nil {
		return s.setState(model.UpdateState{Status: model.UpdateError, Error: installErr.Error()}), nil
	}
	return s.setState(model.UpdateState{Status: model.UpdateDownloaded, LatestVersion: update.Version, Percent: 100}), nil
}

// Install 重启应用以完成更新安装。
func (s *UpdaterService) Install(ctx context.Context) (bool, error) {
	s.mu.Lock()
	status := s.state.Status
	s.mu.Unlock()
	if status != model.UpdateDownloaded {
		return false, nil
	}
	mygo.App.Relaunch()
	return true, nil
}

// StartAutoUpdateCheck 在应用就绪后延迟静默检查一次更新。
func StartAutoUpdateCheck(updater *UpdaterService) {
	go func() {
		time.Sleep(5 * time.Second)
		if !mygo.Updater.Enabled() {
			return
		}
		_, _ = updater.Check(context.Background())
	}()
}