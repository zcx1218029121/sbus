package main

import (
	"crypto/rand"
	"fmt"
	"log"
	"time"
	"trcb/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var creatChan = make(chan *model.MainBranch, 5)

func main() {
	db, err := gorm.Open(sqlite.Open("persistence.db"), &gorm.Config{})
	if err != nil {
		panic(err)
	}
	db.AutoMigrate(&model.MainBranch{})
	db.AutoMigrate(&model.ForkBranch{})
	go func() {
		for {
			time.Sleep(900 * time.Millisecond)
			creatChan <- &model.MainBranch{
				// 主分支的唯一id
				Seq: getUUID(),
				Branch: []*model.ForkBranch{
					{Index: 1, Script: "第一步"},
					{Index: 2, Script: "第二步"},
				},
			}
		}
	}()
	for {
		time.Sleep(100 * time.Millisecond)
		select {
		case req := <-creatChan:
			Creat(db, req)
		default:
			var waitRoom []*model.MainBranch
			//查詢
			db.Where("done=?", false).Preload("Branch").First(&waitRoom)
			for _, branch := range waitRoom {
				//preResult := "{}"
				for i := branch.Stage; uint(i) < uint(len(branch.Branch)); i++ {
					fork := branch.Branch[i]
					if fork.Script == "" {
						forkDone(db, fork, branch, "skip")
					} else {
						if ok, result := Exec(fork, branch.Seq); ok {
							forkDone(db, fork, branch, result)
							//preResult = result
						} else {
							// 分支运行失败 等待下一次重试
							break
						}
					}
				}
				// 检查 是否所有分支都完成
				if branch.Stage >= uint(len(branch.Branch)) {
					//通知服务器 回调 参数已经完成
					db.Model(branch).Update("done", true)
					// 如果不需要保留 可以删除 分支操作
				}

			}
		}
	}
}

// 这里是处理分支 结束
func forkDone(db *gorm.DB, fork *model.ForkBranch, branch *model.MainBranch, params string) error {
	// 1.更新分支的返回值
	err := db.Model(fork).Update("params", params).Error
	if err != nil {
		return err
	}
	// 2.更新主干的 完成步骤数
	err = db.Model(branch).Update("stage", fork.Index).Error
	return err

}

// 这里是插入 主操作和分支
func Creat(db *gorm.DB, req *model.MainBranch) {
	err := db.Create(req).Error
	if err != nil {
		println(err.Error())
	}
}

func getUUID() (uuid string) {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		log.Fatal(err)
	}
	uuid = fmt.Sprintf("%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	return
}


// http 执行  返回两个参数 一个执行是否成功 一个执行结果的json
func Exec(bf *model.ForkBranch, seq string) (bool, string) {
	println(bf.Script + ": " + seq)
	return true, `{"status":0}`
}
