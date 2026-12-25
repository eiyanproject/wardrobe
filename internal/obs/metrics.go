package obs

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/eiyanproject/wardrobe/internal/domain"
)

type Metrics struct {
	Registry *prometheus.Registry
	Requests *prometheus.CounterVec   // route, method, status
	Duration *prometheus.HistogramVec // route
	Errors   *prometheus.CounterVec   // kind
	PageLoad *prometheus.HistogramVec // page
	Cleaned  prometheus.Gauge
	Worn     *prometheus.CounterVec // source
	Tagged   prometheus.Histogram
}

func NewMetrics(version, commit string) *Metrics {
	m := &Metrics{
		Registry: prometheus.NewRegistry(),
		Requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "wardrobe_requests_total", Help: "Requests by route template.",
		}, []string{"route", "method", "status"}),
		Duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "wardrobe_request_duration_seconds", Help: "Time to answer.",
			Buckets: []float64{.005, .01, .025, .05, .1, .2, .3, .5, 1, 2.5, 5, 10},
		}, []string{"route"}),
		Errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "wardrobe_errors_total", Help: "Errors by kind.",
		}, []string{"kind"}),
		PageLoad: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "wardrobe_page_load_seconds", Help: "Time until a screen is shown, measured in the browser.",
			Buckets: []float64{.1, .2, .3, .5, 1, 2, 3, 5, 10},
		}, []string{"page"}),
		Cleaned: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "wardrobe_cleanup_last_success_timestamp", Help: "When the daily clean-up last finished.",
		}),
		Worn: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "wardrobe_outfits_worn_total", Help: "Outfits worn, by whether the app suggested them.",
		}, []string{"source"}),
		Tagged: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "wardrobe_tag_duration_seconds", Help: "Time to tag one photo, successful ones only.",
			Buckets: []float64{.25, .5, 1, 2, 3, 5, 10, 20, 40},
		}),
	}
	for _, source := range domain.Sources {
		m.Worn.WithLabelValues(source) // 0 instead of nothing until the first
	}
	info := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "wardrobe_build_info", Help: "The version that is running.",
	}, []string{"version", "commit"})
	info.WithLabelValues(version, commit).Set(1)
	m.Registry.MustRegister(m.Requests, m.Duration, m.Errors, m.PageLoad, m.Cleaned, m.Worn, m.Tagged, info,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}
