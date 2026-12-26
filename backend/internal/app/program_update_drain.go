package app

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"yingce/backend/internal/kernel"
)

// Intake leases close the race between the last empty-queue observation and a
// request persisting its first task. Internal Agent continuation does not enter
// this gate: its existing execution remains visible until it is terminal.
func (s *Service) AcquireProgramUpdateIntake() (func(), error) {
	s.updateIntakeMu.Lock()
	defer s.updateIntakeMu.Unlock()
	if s.updateIntakeFenced {
		err := kernel.NewAppError(http.StatusServiceUnavailable, "程序正在更新，暂不接受新任务；已有任务、审批和取消仍可继续")
		err.Retryable = true
		return nil, err
	}
	s.updateIntakeActive++
	var once sync.Once
	return func() { once.Do(func() { s.updateIntakeMu.Lock(); s.updateIntakeActive--; s.updateIntakeMu.Unlock() }) }, nil
}

func (s *Service) ProgramUpdateDraining() bool {
	s.updateIntakeMu.Lock()
	defer s.updateIntakeMu.Unlock()
	return s.updateIntakeFenced
}

// A dry admission may finish an existing Agent's approval while new intake is
// fenced. Its registered execution keeps the updater waiting; no task or credit
// reservation is created until the normal approval and admission paths commit.
func (s *Service) programUpdateAllowsAgentPreparation(userID string, req CreateTaskRequest) bool {
	if req.creationPrepare == nil || req.creationPrepare.agentRunID == "" {
		return false
	}
	repo := s.repo
	if req.approvalTx != nil {
		repo = req.approvalTx
	}
	run, err := repo.CloudAgent(userID, req.creationPrepare.agentRunID)
	if err != nil || run.CanvasID != req.ProjectID {
		return false
	}
	switch run.Status {
	case "queued", "running", "waiting_approval", "waiting_user":
		return true
	default:
		return false
	}
}

func (s *Service) ResumeAfterProgramUpdate() {
	s.updateIntakeMu.Lock()
	s.updateIntakeFenced = false
	s.updateIntakeMu.Unlock()
}

func (s *Service) DrainForProgramUpdate(ctx context.Context) (returnErr error) {
	s.updateIntakeMu.Lock()
	s.updateIntakeFenced = true
	s.updateIntakeMu.Unlock()
	defer func() {
		if returnErr != nil {
			s.ResumeAfterProgramUpdate()
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		// Start the database snapshot after observing intake. Otherwise a
		// request could commit and release its lease between the two reads.
		s.updateIntakeMu.Lock()
		requests := s.updateIntakeActive
		s.updateIntakeMu.Unlock()
		activity, err := s.repo.WithContext(ctx).ProgramUpdateActivity()
		if err != nil {
			return fmt.Errorf("读取待完成任务失败：%w", err)
		}
		s.piRunnerMu.Lock()
		runners := len(s.piRunners) + len(s.piRunnerRestarts)
		s.piRunnerMu.Unlock()
		s.approvedMediaMu.Lock()
		mediaWaiters := len(s.approvedMediaWaiters)
		s.approvedMediaMu.Unlock()
		s.approvalFollowUpMu.Lock()
		approvalFollowUps := len(s.approvalFollowUps)
		s.approvalFollowUpMu.Unlock()
		if !activity.Active() && requests == 0 && runners == 0 && mediaWaiters == 0 && approvalFollowUps == 0 && s.ActiveWorkerTasks() == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("排空超时或已取消：任务 %d，本地设备任务 %d，Agent %d（待审批 %d、待输入 %d），请求 %d；已恢复接单", activity.Tasks, activity.BridgeJobs, activity.Agents, activity.WaitingApproval, activity.WaitingUser, requests)
		case <-ticker.C:
		}
	}
}
