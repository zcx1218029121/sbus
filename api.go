package trcb

import (
	"github.com/go-resty/resty/v2"
)

const (
	getModelsPath = "/api/read/all"
	getModelPath  = "/api/read/one"
	reportPath    = "/api/report"
)

var _ Api = (*apiImpl)(nil)

type Api interface {
	GetModel(id string) (*Model, bool)
	GetModels() ([]*Model, error)
	Report([]*Model) error
}

func NewApi(des string) Api {
	return &apiImpl{
		Client: resty.New().SetBaseURL(des),
	}
}

type apiImpl struct {
	*resty.Client
}

// GetModel implements Api.
func (api *apiImpl) GetModel(id string) (*Model, bool) {
	var resp *GetModelResp
	_, err := api.R().SetResult(&resp).SetQueryParam("id", id).Get(getModelPath)
	if err != nil {
		return nil, false
	}
	if resp.Data == nil {
		return nil, false
	}
	return resp.Data, true
}

// GetModels implements Api.
func (api *apiImpl) GetModels() ([]*Model, error) {
	var resp *GetModelsResp
	_, err := api.R().SetResult(&resp).Get(getModelsPath)
	if err != nil {
		return nil, err
	}
	if resp.Data == nil {
		return nil, err
	}
	return resp.Data, err
}

// Report implements Api.
func (api *apiImpl) Report(models []*Model) error {
	_, err := api.R().SetBody(models).Post(reportPath)
	if err != nil {
		return err
	} else {
		return nil
	}
}

type GetModelsResp struct {
	Code int      `json:"code"`
	Msg  string   `json:"msg"`
	Data []*Model `json:"data"`
}
type GetModelResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data *Model `json:"data"`
}
