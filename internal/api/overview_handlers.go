package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const overviewTrendDays = 7

type overviewAssetCount struct {
	Total   int `json:"total"`
	Enabled int `json:"enabled"`
}

type overviewAssets struct {
	Hosts     overviewAssetCount `json:"hosts"`
	Tools     overviewAssetCount `json:"tools"`
	Flows     overviewAssetCount `json:"flows"`
	Schedules overviewAssetCount `json:"schedules"`
}

type overviewTrendDay struct {
	Date    string `json:"date"`
	Success int    `json:"success"`
	Failed  int    `json:"failed"`
	Other   int    `json:"other"`
}

type overviewTrend struct {
	Timezone string             `json:"timezone"`
	Total    int                `json:"total"`
	Success  int                `json:"success"`
	Failed   int                `json:"failed"`
	Other    int                `json:"other"`
	Days     []overviewTrendDay `json:"days"`
}

func overviewHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		assets := overviewAssets{}
		counts := []struct {
			table string
			dst   *overviewAssetCount
		}{
			{"hosts", &assets.Hosts},
			{"tools", &assets.Tools},
			{"flows", &assets.Flows},
			{"schedules", &assets.Schedules},
		}
		for _, item := range counts {
			if err := d.Store.DB.GetContext(ctx, item.dst, `SELECT count(*) AS total,
				COALESCE(SUM(CASE WHEN enabled = 1 THEN 1 ELSE 0 END), 0) AS enabled FROM `+item.table); err != nil {
				fail(c, http.StatusInternalServerError, "internal_error", "统计数据查询失败", nil)
				return
			}
		}

		loc, err := d.Cfg.Location()
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal_error", "时区配置不正确", nil)
			return
		}
		now := time.Now().In(loc)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		start := today.AddDate(0, 0, -(overviewTrendDays - 1))
		trend := overviewTrend{Timezone: loc.String(), Days: make([]overviewTrendDay, 0, overviewTrendDays)}
		for i := 0; i < overviewTrendDays; i++ {
			dayStart := start.AddDate(0, 0, i)
			dayEnd := dayStart.AddDate(0, 0, 1)
			rows := []struct {
				Status string `db:"status"`
				Count  int    `db:"count"`
			}{}
			if err := d.Store.DB.SelectContext(ctx, &rows, `SELECT status, count(*) AS count FROM executions
				WHERE created_at >= ? AND created_at < ? GROUP BY status`,
				dayStart.UnixMilli(), dayEnd.UnixMilli()); err != nil {
				fail(c, http.StatusInternalServerError, "internal_error", "执行趋势查询失败", nil)
				return
			}
			day := overviewTrendDay{Date: dayStart.Format("2006-01-02")}
			for _, row := range rows {
				switch row.Status {
				case "success":
					day.Success += row.Count
				case "failed":
					day.Failed += row.Count
				default:
					day.Other += row.Count
				}
			}
			trend.Days = append(trend.Days, day)
			trend.Success += day.Success
			trend.Failed += day.Failed
			trend.Other += day.Other
		}
		trend.Total = trend.Success + trend.Failed + trend.Other
		ok(c, gin.H{"assets": assets, "trend": trend})
	}
}
