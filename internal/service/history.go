package service

import (
	"errors"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/recorder"
	"slices"
)

func (c *Controller) HistoryFiles() ([]string, error) {
	if c.rec == nil {
		return nil, errors.New("历史记录库不可用，请检查记录目录")
	}
	files, err := c.rec.Files()
	slices.Reverse(files)
	return files, err
}

func (c *Controller) HistorySessions(file string, limit int) ([]recorder.Session, error) {
	if err := c.checkHistoryFile(file); err != nil {
		return nil, err
	}
	return c.rec.SessionsFile(file, limit)
}

func (c *Controller) HistoryPackets(file string, session int64, limit int) ([]device.Event, error) {
	if err := c.checkHistoryFile(file); err != nil {
		return nil, err
	}
	return c.rec.PacketsFile(file, session, limit)
}

func (c *Controller) HistoryEvents(file string, session int64, limit int) ([]recorder.Event, error) {
	if err := c.checkHistoryFile(file); err != nil {
		return nil, err
	}
	return c.rec.RecentEventsFile(file, session, limit)
}

func (c *Controller) checkHistoryFile(file string) error {
	files, err := c.HistoryFiles()
	if err != nil {
		return err
	}
	if !slices.Contains(files, file) {
		return errors.New("未找到选中的记录文件，请刷新列表")
	}
	return nil
}
