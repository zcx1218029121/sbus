package branch

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"time"
	"trcb"
	"trcb/global"
	"trcb/internal/vm"

	"trcb/logger"
	"trcb/model"

	"gorm.io/gorm"
)

var log = logger.WithField("Branch🤵", "Branch mannager")

// 单独启动一个 sqllite db
type BranchMannager struct {
	db *gorm.DB
	// 完成任务定时清理
	ticker *time.Ticker
	//通道
	ch trcb.BranchChannel
	//执行器
	execution trcb.Execution
}

// 创建分支管理器
func NewBranchMannager(db *gorm.DB, ch trcb.BranchChannel, execution trcb.Execution) *BranchMannager {
	db.AutoMigrate(&model.MainBranch{})
	db.AutoMigrate(&model.ForkBranch{})
	return &BranchMannager{
		db:        db,
		ticker:    time.NewTicker(48 * time.Hour),
		ch:        ch,
		execution: execution,
	}
}

// 启动分支管理器
func (m *BranchMannager) Start() {
	defer m.ticker.Stop()
	for {
		time.Sleep(50 * time.Millisecond)

		select {
		//通道中获取下发数据
		case req := <-m.ch.ReciveChan():
			func() {
				defer func() {
					if err := recover(); err != nil {
						req.Done = true
						m.Notice(req)
					}
				}()

				// ! 预先创建订单
				err := m.Creat(req)
				if err != nil {
					log.Errorf(err.Error())
					req.Done = true
					m.Notice(req)
				} else {
					if req.Opt == 1 || req.Opt == 9999 {
						_ = m.db.Model(&model.MainBranch{}).Where("seq=?", req.Seq).Update("done", true).Error
						req.Done = true
						m.Notice(req)
						if req.Opt == 9999 {
							time.Sleep(time.Second * 2)
							global.Exit <- os.Interrupt
						}
					}
				}
				// ! 避免出现 关闭订单请求 比创建订单请求 先到达的情况
				if req.Opt == 1 {
					_ = m.db.Model(&model.MainBranch{}).Where("seq=?", req.Seq).Update("done", true).Error
					req.Done = true
					m.Notice(req)
				}

				// 强制结束挂起的任务

			}()
			//定时任务48小时删除一次任务结束数据
		case <-m.ticker.C:
			func() {
				defer func() {
					if err := recover(); err != nil {
						log.Error(err)
					}
				}()
				var outRoom []*model.MainBranch
				m.db.Where("done=?", true).Preload("Branch").Find(&outRoom)
				for _, v := range outRoom {
					for _, fork := range v.Branch {
						m.db.Unscoped().Delete(fork)
					}
					m.db.Unscoped().Delete(v)
				}

			}()

		default:
			//执行分支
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
	return m.Notice(resp)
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

func (m *BranchMannager) forkDoneAndGoto(fork *model.ForkBranch, branch *model.MainBranch, result string, stage uint) error {
	// 1.更新分支的返回值
	err := m.db.Model(fork).Update("result", result).Error
	if err != nil {
		return err
	}
	// 2.更新主干的 完成步骤数 由脚本指定前往哪个步骤
	err = m.db.Model(branch).Update("stage", stage).Error
	return err
}

func (m *BranchMannager) forkError(fork *model.ForkBranch, branch *model.MainBranch, result string) error {
	err := m.db.Transaction(func(tx *gorm.DB) error {

		err := m.db.Model(branch).Update("stage", fork.Index).Error
		if err != nil {
			return err
		}
		err = m.db.Model(fork).Updates(&model.ForkBranch{Result: result, Status: 1}).Error
		if err != nil {
			return err
		}
		// 2.更新主干的 完成步骤数
		err = m.db.Model(branch).Update("done", true).Update("code", model.Crash).Error
		return err
	})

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

func (m *BranchMannager) Notice(branch *model.MainBranch) error {
	if global.GVA_CONFIG.Local.Log != "debug" {
		for _, v := range branch.Branch {
			v.Script = ""
		}
	}
	req, err := json.Marshal(branch)
	if err != nil {
		return err
	}
	return m.ch.Notice(req)
}

func (m *BranchMannager) ExecBranchs() {
	// 出现不可预期的错误 强制结束所有 运行中的 branch 并通知mqtt
	defer func() {
		if err := recover(); err != nil {

			var waitRoom []*model.MainBranch
			m.db.Where("done=?", false).Preload("Branch").Find(&waitRoom)
			for _, v := range waitRoom {
				m.db.Model(v).Update("done", true)
				m.NoticeDone(v)
			}
		}
	}()
	var waitRoom []*model.MainBranch
	//查询预加载主流程正在执行中的数据
	m.db.Where("done=?", false).Preload("Branch").Find(&waitRoom)
	//将正在执行中的任务存入本地缓存
	global.GVA_BACH = waitRoom
	//遍历主分支
	for _, branch := range waitRoom {
		//对主分支下子分支进行排序
		sort.SliceStable(branch.Branch, func(i, j int) bool {
			return branch.Branch[i].Index < branch.Branch[j].Index
		})
		//主分支返回参数赋值为空对象
		preResult := "{}"
		//最大重试次数
		if branch.MaxRetry > 0 {
			m.db.Model(branch).Update("retry", branch.Retry+1)
		}
		//遍历子分支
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
				//脚本执行器
				ok, result, stage, err := m.execution.Exec(fork.Des, fork.Script, params)
				if err != nil {
					m.forkError(fork, branch, err.Error())
					m.NoticeDone(branch)
					break
				}
				if ok {
					if stage >= 0 {
						m.forkDoneAndGoto(fork, branch, result, uint(stage))
						break
					} else {
						m.forkDone(fork, branch, result)
					}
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
