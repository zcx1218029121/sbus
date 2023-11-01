package branch

import (
	"encoding/json"
	"errors"
	"sort"
	"time"
	"trcb/global"
	"trcb/internal/vm"
	"trcb/logger"
	"trcb/model"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"gorm.io/gorm"
)

var log = logger.WithField("Branch🤵", "Branch mannager")

// 单独启动一个 sqllite db
type BranchMannager struct {
	db     *gorm.DB
	ticker *time.Ticker
}

// 发送分支给  mb *model.MainBranch
func (m *BranchMannager) Exec(mb *model.MainBranch) {
	global.GVA_BCH <- mb
}

// 创建分支管理器
func NewBranchMannager(db *gorm.DB) *BranchMannager {
	db.AutoMigrate(&model.MainBranch{})
	db.AutoMigrate(&model.ForkBranch{})
	token := global.GVA_CLI.Subscribe(global.GVA_CONFIG.Mqtt.ReceiveTopic, 1, func(c mqtt.Client, m mqtt.Message) {
		mb := &model.MainBranch{}
		println(string(m.Payload()))
		err := json.Unmarshal(m.Payload(), &mb)
		if err != nil {
			log.Error(err)
		}
		global.GVA_BCH <- mb
	})
	token.Wait()
	return &BranchMannager{
		db:     db,
		ticker: time.NewTicker(48 * time.Hour),
	}
}

// 启动分支管理器
func (m *BranchMannager) Start() {
	defer m.ticker.Stop()
	for {
		time.Sleep(500 * time.Millisecond)
		select {
		case req := <-global.GVA_BCH:
			func() {
				defer func() {
					if err := recover(); err != nil {
						req.Done = true
						Notice(req)
					}
				}()

				if req.Opt == 0 {
					err := m.Creat(req)
					if err != nil {
						log.Errorf(err.Error())
						req.Done = true
						Notice(req)
					}
				}
				// 强制结束挂起的任务
				if req.Opt == 1 {
					_ = m.db.Model(&model.MainBranch{}).Where("seq=?", req.Seq).Update("done", true).Error
					req.Done = true
					Notice(req)
				}
			}()
		case <-m.ticker.C:
			func() {
				defer func() {
					if err := recover(); err != nil {
						log.Error(err)
					}
				}()
				var outRoom []*model.MainBranch
				m.db.Where("done=?", true).Preload("Branch").First(&outRoom)
				for _, v := range outRoom {
					for _, fork := range v.Branch {
						m.db.Unscoped().Delete(fork)
					}
					m.db.Unscoped().Delete(v)
				}

			}()

		default:
			m.ExecBranchs()
		}
	}
}
func (m *BranchMannager) NoticeDone(branch *model.MainBranch) error {
	resp := &model.MainBranch{}
	err := m.db.Preload("Branch").First(&resp, branch.ID).Error
	if err != nil {
		return err
	}
	return Notice(resp)
}

// 分支完成
func (m *BranchMannager) forkDone(fork *model.ForkBranch, branch *model.MainBranch, result string) error {
	// 1.更新分支的返回值
	err := m.db.Model(fork).Update("result", result).Error
	if err != nil {
		return err
	}
	// 2.更新主干的 完成步骤数
	err = m.db.Model(branch).Update("stage", fork.Index).Error
	return err
}
func (m *BranchMannager) forkError(fork *model.ForkBranch, branch *model.MainBranch, result string) error {
	err := m.db.Model(fork).Updates(&model.ForkBranch{Result: result, Status: 1}).Error
	if err != nil {
		return err
	}
	err = m.db.Model(branch).Update("done", true).Error
	return err
}

func (m *BranchMannager) Creat(req *model.MainBranch) error {
	return m.db.Create(req).Error
}

// 调用lua
func Exec(bf *model.ForkBranch, params map[string]string) (bool, string, error) {
	fun := vm.NewFun(bf.Script, "", params)
	r, err := fun.Do()

	if err != nil {
		return false, "", err
	} else {

		if v, ok := r["status"]; ok {
			result, err := json.Marshal(r)
			if err != nil {
				return false, "", err
			}
			// 手动抛出异常 强制结束
			if v.(float64) == -100 {
				return false, "", errors.New("abort")
			}
			return v.(float64) == 0, string(result), nil
		} else {
			return false, "", nil
		}
	}
}
func Notice(branch *model.MainBranch) error {
	req, err := json.Marshal(branch)
	if err != nil {
		return err
	}
	token := global.GVA_CLI.Publish(global.GVA_CONFIG.Mqtt.SendTopic, 1, false, req)
	if token.Error() != nil {
		return token.Error()
	}
	return nil
}
func (m *BranchMannager) ExecBranchs() {
	// 出现不可预期的错误 强制结束所有 运行中的 branch 并通知mqtt
	defer func() {
		if err := recover(); err != nil {
			var waitRoom []*model.MainBranch
			m.db.Where("done=?", false).Preload("Branch").First(&waitRoom)
			for _, v := range waitRoom {
				m.db.Model(v).Update("done", true)
				m.NoticeDone(v)
			}
		}
	}()
	var waitRoom []*model.MainBranch
	m.db.Where("done=?", false).Preload("Branch").First(&waitRoom)
	for _, branch := range waitRoom {
		sort.SliceStable(branch.Branch, func(i, j int) bool {
			return branch.Branch[i].Index < branch.Branch[j].Index
		})
		preResult := "{}"
		if branch.MaxRetry > 0 {
			m.db.Model(branch).Update("retry", branch.Retry+1)
		}

		for i := branch.Stage; uint(i) < uint(len(branch.Branch)); i++ {
			//判断主分支状态
			if branch.Stage == 0 {
				preResult = "{}"
			} else {
				preResult = branch.Branch[i-1].Result
			}
			fork := branch.Branch[i]
			if fork.Script == "" {
				m.forkDone(fork, branch, "skip")
				m.NoticeDone(branch)
			} else {
				params := make(map[string]string)
				if branch.Params != "" {
					params["mainParms"] = branch.Params
				} else {
					params["mainParms"] = "{}"
				}
				params["preResult"] = preResult
				if fork.Params != "" {
					params["curParms"] = fork.Params
				} else {
					params["curParms"] = "{}"
				}
				ok, result, err := Exec(fork, params)
				if err != nil {
					m.forkError(fork, branch, err.Error())
					m.NoticeDone(branch)
					break
				}
				if ok {
					m.forkDone(fork, branch, result)
					preResult = result
					m.NoticeDone(branch)
				} else {
					break
				}
			}
		}
		// 检查 是否所有分支都完成  或者重试被用尽
		if branch.Stage >= uint(len(branch.Branch)) || (branch.MaxRetry != 0 && branch.MaxRetry < branch.Retry) {
			//通知服务器 回调 参数已经完成
			m.db.Model(branch).Update("done", true)
			m.NoticeDone(branch)
		}
	}

}
