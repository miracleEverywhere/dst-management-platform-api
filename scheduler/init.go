package scheduler

import (
	"dst-management-platform-api/database/dao"
	"dst-management-platform-api/logger"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"
)

var (
	timeWithSeconds    = regexp.MustCompile(`(?m)^\d{1,2}:\d\d:\d\d$`)
	timeWithoutSeconds = regexp.MustCompile(`(?m)^\d{1,2}:\d\d$`)
)

// Start 开启定时任务
func Start(roomDao *dao.RoomDAO, worldDao *dao.WorldDAO, roomSettingDao *dao.RoomSettingDAO, globalSettingDao *dao.GlobalSettingDAO, uidMapDao *dao.UidMapDAO) {
	DBHandler = newDBHandler(roomDao, worldDao, roomSettingDao, globalSettingDao, uidMapDao)
	initJobs()
	registerJobs()
	Scheduler.Start()
}

// UpdateJob 更新指定任务
// 先创建新任务，成功后再移除旧任务：创建失败时保留旧任务，避免任务被删掉却没有替代。
func UpdateJob(jobConfig *JobConfig) error {
	jobMutex.Lock()
	defer jobMutex.Unlock()

	if err := ValidateInterval(jobConfig.TimeType, jobConfig.Interval); err != nil {
		return fmt.Errorf("%w, 任务名: %s", err, jobConfig.Name)
	}

	var definition gocron.JobDefinition
	jobOptions := []gocron.JobOption{
		gocron.WithEventListeners(gocron.AfterJobRunsWithPanic(
			// 任务执行中的panic由gocron捕获并交给监听器记录日志，避免整个进程退出
			func(_ uuid.UUID, jobName string, recoverData any) {
				logger.Logger.Errorf("[定时任务]：任务[%s]执行发生panic，已恢复, err: %v", jobName, recoverData)
			},
		)),
	}

	switch jobConfig.TimeType {
	case SecondType:
		definition = gocron.DurationJob(time.Duration(jobConfig.Interval) * time.Second)
		// 与v1保持一致：间隔任务创建后立即执行一次，之后按间隔调度
		jobOptions = append(jobOptions, gocron.WithStartAt(gocron.WithStartImmediately()))
	case MinuteType:
		definition = gocron.DurationJob(time.Duration(jobConfig.Interval) * time.Minute)
		jobOptions = append(jobOptions, gocron.WithStartAt(gocron.WithStartImmediately()))
	case HourType:
		definition = gocron.DurationJob(time.Duration(jobConfig.Interval) * time.Hour)
		jobOptions = append(jobOptions, gocron.WithStartAt(gocron.WithStartImmediately()))
	case DayType:
		atTimes, err := parseDayAt(jobConfig.DayAt)
		if err != nil {
			return fmt.Errorf("%w, 任务名: %s", err, jobConfig.Name)
		}
		definition = gocron.DailyJob(1, gocron.NewAtTimes(atTimes[0], atTimes[1:]...))
	default:
		return fmt.Errorf("未知的时间类型: %s, 任务名: %s", jobConfig.TimeType, jobConfig.Name)
	}

	logger.Logger.Debugf("正在创建定时任务, name: %v, type: %v", jobConfig.Name, jobConfig.TimeType)

	job, err := Scheduler.NewJob(definition, gocron.NewTask(jobConfig.Func, jobConfig.Args...), jobOptions...)
	if err != nil {
		return err
	}

	// 移除现有任务，必须在创建成功之后，保留旧任务作为失败回退
	if oldJob, exists := currentJobs[jobConfig.Name]; exists {
		if err := Scheduler.RemoveJob(oldJob.ID()); err != nil {
			removeErr := Scheduler.RemoveJob(job.ID())
			if removeErr != nil {
				logger.Logger.Errorf("回滚新定时任务[%s]失败, err: %v", jobConfig.Name, removeErr)
			}
			return fmt.Errorf("移除已有定时任务[%s]失败: %w", jobConfig.Name, err)
		}
		delete(currentJobs, jobConfig.Name)
		logger.Logger.Debug(fmt.Sprintf("发现已存在定时任务[%s]，移除", jobConfig.Name))
	}

	currentJobs[jobConfig.Name] = job
	logger.Logger.Debug(fmt.Sprintf("定时任务[%s]已写入任务池", jobConfig.Name))

	return nil
}

// DeleteJob 删除指定任务
func DeleteJob(jobName string) {
	jobMutex.Lock()
	defer jobMutex.Unlock()

	if job, exists := currentJobs[jobName]; exists {
		if err := Scheduler.RemoveJob(job.ID()); err != nil {
			logger.Logger.Warnf("删除定时任务[%s]失败: %v", jobName, err)
		}
		delete(currentJobs, jobName)
		logger.Logger.Debug(fmt.Sprintf("删除定时任务[%s]", jobName))
	}
}

// parseDayAt 解析每日任务的执行时间，兼容HH:MM、HH:MM:SS以及分号分隔的多个时间。
func parseDayAt(value string) ([]gocron.AtTime, error) {
	parts := strings.Split(value, ";")
	atTimes := make([]gocron.AtTime, 0, len(parts))
	for _, part := range parts {
		var layout string
		switch {
		case timeWithSeconds.MatchString(part):
			layout = "15:04:05"
		case timeWithoutSeconds.MatchString(part):
			layout = "15:04"
		default:
			return nil, errors.New("gocron: the given time format is not supported")
		}
		parsed, err := time.Parse(layout, part)
		if err != nil {
			return nil, errors.New("gocron: the given time format is not supported")
		}
		atTimes = append(atTimes, gocron.NewAtTime(uint(parsed.Hour()), uint(parsed.Minute()), uint(parsed.Second())))
	}
	return atTimes, nil
}

// GetJobsByType 根据任务名获取定时任务
func GetJobsByType(roomID int, jobType string) []string {
	jobMutex.Lock()
	defer jobMutex.Unlock()

	var n []string
	for jobName, _ := range currentJobs {
		logger.Logger.Debugf("定时任务名, jobName: %v, jobType: %v", jobName, jobType)
		if strings.HasSuffix(jobName, jobType) {
			s := strings.Split(jobName, "-")
			if s[0] == strconv.Itoa(roomID) {
				n = append(n, jobName)
			}
		}
	}

	if n == nil {
		return []string{}
	}

	return n
}

// GetJobsByRoomID 根据房间ID获取定时任务
func GetJobsByRoomID(roomID int) []string {
	jobMutex.Lock()
	defer jobMutex.Unlock()

	var n []string
	for jobName, _ := range currentJobs {
		jobNameParts := strings.Split(jobName, "-")
		if jobNameParts[0] == strconv.Itoa(roomID) {
			n = append(n, jobName)
		}
	}

	if n == nil {
		return []string{}
	}

	return n
}
