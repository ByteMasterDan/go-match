package match

import (
	"fmt"
	"strconv"
	"time"

	"compensa/internal/config"
	"compensa/internal/model"
	"compensa/internal/normalize"

	"github.com/shopspring/decimal"
)

type Engine struct {
	tolerance decimal.Decimal
}

func NewEngine() *Engine {
	return &Engine{
		tolerance: decimal.NewFromFloat(config.ToleranciaMonto()),
	}
}

type batchKey struct {
	lote    int
	agencia int
	date    string
}

type batchGroup struct {
	key     batchKey
	records []model.TransRecord
	total   decimal.Decimal
}

func (e *Engine) Run(ckscan []model.CkscanRecord, sicom []model.SicomRecord, trans []model.TransRecord) *model.ReconcileResult {
	events := e.buildEvents(ckscan)
	e.matchLayer1(events, sicom)
	e.matchLayer1Agencia(events, sicom)
	e.matchLayer1Fallback(events, sicom)
	e.matchLayer2(events, trans)
	e.matchLayer3(events, trans)
	unresolved := e.matchLayer4(events, trans)

	orphanSicom := e.unmatchedSicom(sicom, events)
	orphanTrans := e.unmatchedTrans(trans, events)

	return &model.ReconcileResult{
		Events:            events,
		OrphanSicom:       orphanSicom,
		OrphanTrans:       orphanTrans,
		UnresolvedBatches: unresolved,
	}
}

func (e *Engine) buildEvents(ckscan []model.CkscanRecord) []model.ChequeEvent {
	events := make([]model.ChequeEvent, 0, len(ckscan))
	for _, c := range ckscan {
		ev := model.ChequeEvent{
			ID:             normalize.ChequeEventID(c.CuentaReceptor, c.NumCheque, c.Monto, c.FechaOp),
			CuentaReceptor: c.CuentaReceptor,
			NumCheque:      c.NumCheque,
			Monto:          c.Monto,
			Banco:          c.Banco,
			BIC:            c.BIC,
			NIU:            c.NIU,
			EstadoCK:       c.Estado,
			FechaOp:        c.FechaOp,
			Ckscan:         c,
			Lifecycle:      model.LifecycleRegistrado,
		}
		switch c.Estado {
		case "S":
			ev.Lifecycle = model.LifecycleEscaneado
		case "R":
			ev.Lifecycle = model.LifecycleRechazadoLocal
		case "P":
			ev.Lifecycle = model.LifecycleRegistrado
		}
		events = append(events, ev)
	}
	return events
}

func (e *Engine) matchLayer1(events []model.ChequeEvent, sicom []model.SicomRecord) {
	type sicomGroup struct {
		records []model.SicomRecord
	}
	groups := make(map[string][]model.SicomRecord)
	for _, s := range sicom {
		key := normalize.SicomKey(s.CuentaReceptor, s.Monto, s.FechaEfectiva, s.Receptor)
		groups[key] = append(groups[key], s)
	}

	ckGroups := make(map[string][]int)
	for i, ev := range events {
		key := normalize.SicomKey(ev.CuentaReceptor, ev.Monto, ev.FechaOp, ev.BIC)
		ckGroups[key] = append(ckGroups[key], i)
	}

	usedSicom := make(map[int]bool)

	for key, indices := range ckGroups {
		sicomCandidates := groups[key]
		if len(sicomCandidates) == 0 {
			continue
		}

		if len(sicomCandidates) == 1 && len(indices) == 1 {
			idx := indices[0]
			s := sicomCandidates[0]
			conf := model.ConfidenceExact
			events[idx].Sicom = &model.SicomMatch{Record: s, Confidence: conf}
			usedSicom[s.RowNum] = true
			e.applySicomLifecycle(&events[idx])
			continue
		}

		// Try disambiguate by send time ordering when counts match
		if len(sicomCandidates) == len(indices) && len(indices) > 1 {
			e.assignOrdered(events, indices, sicomCandidates, usedSicom)
			continue
		}

		// Ambiguous: mark all involved events
		for _, idx := range indices {
			events[idx].Anomalies = append(events[idx].Anomalies, model.Anomaly{
				Code:       "DUPLICADO_AMBIGUO",
				Severity:   model.SeverityMedia,
				Message:    "Multiples candidatos SICOM para mismo cuenta/monto/fecha/BIC",
				EntityID:   events[idx].ID,
				EntityType: "cheque",
				Details: map[string]string{
					"candidatos_ckscan": strconv.Itoa(len(indices)),
					"candidatos_sicom":  strconv.Itoa(len(sicomCandidates)),
				},
			})
		}
	}
}

func sicomKeyNoBIC(cuenta string, monto decimal.Decimal, fecha time.Time) string {
	return fmt.Sprintf("%s|%s|%s", normalize.Account(cuenta), monto.StringFixed(2), normalize.FormatDateYYYYMMDD(fecha))
}

func (e *Engine) matchLayer1Agencia(events []model.ChequeEvent, sicom []model.SicomRecord) {
	groups := make(map[string][]model.SicomRecord)
	for _, s := range sicom {
		key := normalize.SicomKey(s.CuentaReceptor, s.Monto, s.FechaEfectiva, s.Receptor)
		groups[key] = append(groups[key], s)
	}

	for i := range events {
		ev := &events[i]
		if ev.Sicom != nil {
			continue
		}
		agencia := ev.Ckscan.Agencia
		for _, fecha := range config.FechasLiquidacionBusqueda(ev.FechaOp, agencia) {
			key := normalize.SicomKey(ev.CuentaReceptor, ev.Monto, fecha, ev.BIC)
			candidates := groups[key]
			if len(candidates) != 1 {
				continue
			}
			s := candidates[0]
			if e.isSicomUsed(s, events) {
				continue
			}
			ev.Sicom = &model.SicomMatch{Record: s, Confidence: model.ConfidencePartial}
			e.applySicomLifecycle(ev)
			break
		}
	}
}

func (e *Engine) matchLayer1Fallback(events []model.ChequeEvent, sicom []model.SicomRecord) {
	groups := make(map[string][]model.SicomRecord)
	for _, s := range sicom {
		if e.isSicomUsed(s, events) {
			continue
		}
		key := sicomKeyNoBIC(s.CuentaReceptor, s.Monto, s.FechaEfectiva)
		groups[key] = append(groups[key], s)
	}

	for i := range events {
		ev := &events[i]
		if ev.Sicom != nil {
			continue
		}
		key := sicomKeyNoBIC(ev.CuentaReceptor, ev.Monto, ev.FechaOp)
		candidates := groups[key]
		if len(candidates) != 1 {
			continue
		}
		s := candidates[0]
		ev.Sicom = &model.SicomMatch{Record: s, Confidence: model.ConfidencePartial}
		e.applySicomLifecycle(ev)
	}
}

func (e *Engine) isSicomUsed(s model.SicomRecord, events []model.ChequeEvent) bool {
	for _, ev := range events {
		if ev.Sicom != nil && ev.Sicom.Record.RowNum == s.RowNum {
			return true
		}
	}
	return false
}

func (e *Engine) assignOrdered(events []model.ChequeEvent, indices []int, sicomCandidates []model.SicomRecord, usedSicom map[int]bool) {
	// Sort by hora envio implicitly via slice order; assign 1:1 in order
	for i, idx := range indices {
		if i >= len(sicomCandidates) {
			break
		}
		s := sicomCandidates[i]
		events[idx].Sicom = &model.SicomMatch{Record: s, Confidence: model.ConfidenceExact}
		usedSicom[s.RowNum] = true
		e.applySicomLifecycle(&events[idx])
	}
}

func (e *Engine) applySicomLifecycle(ev *model.ChequeEvent) {
	if ev.Sicom == nil {
		return
	}
	estado := ev.Sicom.Record.Estado
	if normalize.IsSICOMAceptado(estado) {
		ev.Lifecycle = model.LifecycleLiquidado
	} else if normalize.IsSICOMRechazado(estado) {
		ev.Lifecycle = model.LifecycleRechazadoSICOM
	} else {
		ev.Lifecycle = model.LifecycleEnSICOM
	}
}

func (e *Engine) matchLayer2(events []model.ChequeEvent, trans []model.TransRecord) {
	rechazos := config.FilterTransByRegla(trans, config.CuentaRechazos(), config.ReglaRechazos())
	used := make(map[int]bool)

	for i := range events {
		ev := &events[i]
		for _, t := range rechazos {
			if used[t.RowNum] {
				continue
			}
			numChq := t.NumCheque
			if numChq == 0 {
				numChq = normalize.ExtractChequeFromDesc(t.Descripcion)
			}
			if numChq != ev.NumCheque {
				continue
			}
			if !normalize.AmountsEqual(t.Monto, ev.Monto, config.ToleranciaMonto()) {
				continue
			}
			ev.TransRechazo = &model.TransMatch{
				Records:    []model.TransRecord{t},
				Confidence: model.ConfidenceExact,
				Layer:      2,
			}
			used[t.RowNum] = true
			break
		}
	}
}

func (e *Engine) matchLayer3(events []model.ChequeEvent, trans []model.TransRecord) {
	cargos := config.FilterTransByRegla(trans, config.CuentaCompensacion(), config.ReglaCompensacion())
	used := make(map[int]bool)

	for i := range events {
		ev := &events[i]
		if ev.TransCargo != nil {
			continue
		}
		for _, t := range cargos {
			if used[t.RowNum] {
				continue
			}
			matched := false
			if t.NumCheque != 0 && t.NumCheque == ev.NumCheque &&
				normalize.AmountsEqual(t.Monto, ev.Monto, config.ToleranciaMonto()) {
				matched = true
			}
			if !matched && t.CuentaCliente != 0 &&
				normalize.Account(fmtAccount(t.CuentaCliente)) == ev.CuentaReceptor &&
				normalize.AmountsEqual(t.Monto, ev.Monto, config.ToleranciaMonto()) {
				matched = true
			}
			if matched {
				ev.TransCargo = &model.TransMatch{
					Records:    []model.TransRecord{t},
					Confidence: model.ConfidenceExact,
					Layer:      3,
				}
				used[t.RowNum] = true
				if ev.Lifecycle == model.LifecycleRegistrado || ev.Lifecycle == model.LifecycleEscaneado {
					if ev.TransCargo != nil {
						ev.Lifecycle = model.LifecycleEscaneado
					}
				}
				break
			}
		}
	}
}

func fmtAccount(n int64) string {
	return normalize.Account(strconv.FormatInt(n, 10))
}

func (e *Engine) matchLayer4(events []model.ChequeEvent, trans []model.TransRecord) []model.UnresolvedBatch {
	cargos := config.FilterTransByRegla(trans, config.CuentaCompensacion(), config.ReglaCompensacion())
	usedTrans := transUsedByEvents(events)
	usedEvents := eventsWithTransCargo(events)

	var unresolved []model.UnresolvedBatch
	batches := groupBatches(cargos, usedTrans)
	for _, batch := range batches {
		unmatched := unmatchedEventsForDate(events, batch.key.date, usedEvents)
		if len(unmatched) == 0 {
			if len(batch.records) > 0 {
				unresolved = append(unresolved, model.UnresolvedBatch{
					Lote: batch.key.lote, Agencia: batch.key.agencia,
					Fecha: batch.key.date, Total: batch.total, Records: batch.records,
				})
			}
			continue
		}
		amounts := make([]decimal.Decimal, len(unmatched))
		for i, idx := range unmatched {
			amounts[i] = events[idx].Monto
		}
		subset := subsetSum(amounts, batch.total, e.tolerance)
		if subset == nil {
			unresolved = append(unresolved, model.UnresolvedBatch{
				Lote: batch.key.lote, Agencia: batch.key.agencia,
				Fecha: batch.key.date, Total: batch.total, Records: batch.records,
			})
			continue
		}
		matchedRecords := batch.records
		for _, si := range subset {
			idx := unmatched[si]
			if events[idx].TransCargo != nil {
				continue
			}
			events[idx].TransCargo = &model.TransMatch{
				Records:    matchedRecords,
				Confidence: model.ConfidenceComposite,
				Layer:      4,
			}
			usedEvents[idx] = true
			for _, t := range matchedRecords {
				usedTrans[t.RowNum] = true
			}
		}
	}
	return unresolved
}

func transUsedByEvents(events []model.ChequeEvent) map[int]bool {
	used := make(map[int]bool)
	for _, ev := range events {
		if ev.TransCargo != nil {
			for _, t := range ev.TransCargo.Records {
				used[t.RowNum] = true
			}
		}
		if ev.TransRechazo != nil {
			for _, t := range ev.TransRechazo.Records {
				used[t.RowNum] = true
			}
		}
	}
	return used
}

func eventsWithTransCargo(events []model.ChequeEvent) map[int]bool {
	m := make(map[int]bool)
	for i, ev := range events {
		if ev.TransCargo != nil {
			m[i] = true
		}
	}
	return m
}

func groupBatches(cargos []model.TransRecord, used map[int]bool) []batchGroup {
	groups := make(map[batchKey]*batchGroup)
	for _, t := range cargos {
		if used[t.RowNum] {
			continue
		}
		key := batchKey{
			lote:    t.Lote,
			agencia: t.Agencia,
			date:    normalize.FormatDateYYYYMMDD(t.FechaOp),
		}
		g, ok := groups[key]
		if !ok {
			g = &batchGroup{key: key}
			groups[key] = g
		}
		g.records = append(g.records, t)
		g.total = g.total.Add(t.Monto)
	}
	out := make([]batchGroup, 0, len(groups))
	for _, g := range groups {
		if len(g.records) > 1 || g.total.GreaterThan(decimal.Zero) {
			out = append(out, *g)
		}
	}
	return out
}

func unmatchedEventsForDate(events []model.ChequeEvent, date string, used map[int]bool) []int {
	var idxs []int
	for i, ev := range events {
		if used[i] {
			continue
		}
		if ev.TransCargo != nil {
			continue
		}
		if normalize.FormatDateYYYYMMDD(ev.FechaOp) == date {
			idxs = append(idxs, i)
		}
	}
	return idxs
}

func subsetSum(amounts []decimal.Decimal, target decimal.Decimal, tolerance decimal.Decimal) []int {
	n := len(amounts)
	if n == 0 || n > 20 {
		return nil
	}
	var result []int
	var search func(pos int, sum decimal.Decimal, picked []int)
	search = func(pos int, sum decimal.Decimal, picked []int) {
		if result != nil {
			return
		}
		diff := sum.Sub(target).Abs()
		if diff.LessThanOrEqual(tolerance) && len(picked) > 0 {
			result = append([]int{}, picked...)
			return
		}
		if pos >= n || sum.Sub(target).GreaterThan(tolerance) {
			return
		}
		// include
		search(pos+1, sum.Add(amounts[pos]), append(picked, pos))
		// exclude
		search(pos+1, sum, picked)
	}
	search(0, decimal.Zero, nil)
	return result
}

func (e *Engine) unmatchedSicom(sicom []model.SicomRecord, events []model.ChequeEvent) []model.SicomRecord {
	matched := make(map[int]bool)
	for _, ev := range events {
		if ev.Sicom != nil {
			matched[ev.Sicom.Record.RowNum] = true
		}
	}
	var out []model.SicomRecord
	for _, s := range sicom {
		if !matched[s.RowNum] {
			out = append(out, s)
		}
	}
	return out
}

func (e *Engine) unmatchedTrans(trans []model.TransRecord, events []model.ChequeEvent) []model.TransRecord {
	used := transUsedByEvents(events)
	var out []model.TransRecord
	for _, t := range trans {
		isComp := config.MatchesRegla(t, config.CuentaCompensacion(), config.ReglaCompensacion())
		isRech := config.MatchesRegla(t, config.CuentaRechazos(), config.ReglaRechazos())
		if !isComp && !isRech {
			continue
		}
		if !used[t.RowNum] {
			out = append(out, t)
		}
	}
	return out
}
