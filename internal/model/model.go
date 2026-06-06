package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type LifecycleState string

const (
	LifecycleRegistrado      LifecycleState = "Registrado"
	LifecycleEscaneado       LifecycleState = "Escaneado"
	LifecycleEnSICOM         LifecycleState = "EnSICOM"
	LifecycleLiquidado       LifecycleState = "Liquidado"
	LifecycleRechazadoSICOM  LifecycleState = "RechazadoSICOM"
	LifecycleRechazadoLocal  LifecycleState = "RechazadoLocal"
	LifecycleSinContabilizar LifecycleState = "SinContabilizar"
	LifecycleSaldoVivo       LifecycleState = "SaldoVivo"
	LifecycleAnomalia        LifecycleState = "Anomalia"
	LifecycleRechazadoManual   LifecycleState = "RechazadoManual"
	LifecyclePendienteLiquidacion LifecycleState = "PendienteLiquidacion"
)

type MatchConfidence string

const (
	ConfidenceExact     MatchConfidence = "EXACT"
	ConfidenceComposite MatchConfidence = "COMPOSITE_RESOLVED"
	ConfidenceAmbiguous MatchConfidence = "DUPLICATE_AMBIGUOUS"
	ConfidencePartial   MatchConfidence = "PARTIAL"
)

type Severity string

const (
	SeverityCritica Severity = "Critica"
	SeverityAlta    Severity = "Alta"
	SeverityMedia   Severity = "Media"
	SeverityBaja    Severity = "Baja"
)

type CkscanRecord struct {
	RowNum       int
	TipoCuenta   int
	CuentaReceptor string
	NumCheque    int64
	Monto        decimal.Decimal
	TipoCheque   int
	Banco        int
	Agencia      int
	Cajero       int
	Hora         int
	Dia          int
	Mes          int
	Anio         int
	Nombre       string
	Estado       string // P|S|R
	NIU          int64
	RefCajero    int
	FechaEnvio   int // YYYYMMDD
	HoraEnvio    int
	Ventana      int
	FechaOp      time.Time
	BIC          string
}

type SicomRecord struct {
	RowNum             int
	Numero             int
	TipoItem           string
	Secuencia          int64
	Remitente          string
	Receptor           string
	Moneda             string
	Monto              decimal.Decimal
	FechaEfectiva      time.Time
	CuentaReceptor     string
	CodigoErr          string
	Estado             string
	EstadoCompensacion string
}

type TransRecord struct {
	RowNum       int
	Lote         int
	Agencia      int
	Moneda       string
	CuentaContable string
	CuentaCliente int64
	Anio         int
	Mes          int
	Dia          int
	CodTrans     string
	Descripcion  string
	Monto        decimal.Decimal
	TipoMov      int // 5=abono, 0=cargo
	Usuario      string
	NumCheque    int64
	NumCliente   int64
	FechaOp      time.Time
}

type TransMatch struct {
	Records    []TransRecord
	Confidence MatchConfidence
	Layer      int
}

type SicomMatch struct {
	Record     SicomRecord
	Confidence MatchConfidence
}

type ChequeEvent struct {
	ID             string
	CuentaReceptor string
	NumCheque      int64
	Monto          decimal.Decimal
	Banco          int
	BIC            string
	NIU            int64
	EstadoCK       string
	FechaOp        time.Time
	Ckscan         CkscanRecord
	TransCargo     *TransMatch
	TransRechazo   *TransMatch
	Sicom          *SicomMatch
	Lifecycle      LifecycleState
	Anomalies      []Anomaly
}

type Anomaly struct {
	Code        string
	Severity    Severity
	Message     string
	EntityID    string
	EntityType  string
	Details     map[string]string
}

type DailyTotals struct {
	TotalCargosTrans      decimal.Decimal
	TotalAbonosRechazo    decimal.Decimal
	TotalCkscanRegistrado decimal.Decimal
	TotalCkscanEscaneado  decimal.Decimal
	TotalSICOMAceptado    decimal.Decimal
	TotalSICOMRechazado   decimal.Decimal
	SaldoVivoContable     decimal.Decimal
	SaldoExplicadoSICOM   decimal.Decimal
	Brecha                decimal.Decimal
}

type ReconcileResult struct {
	RunID             int64
	FechaOp           time.Time
	FechaStr          string
	Events            []ChequeEvent
	OrphanSicom       []SicomRecord
	OrphanTrans       []TransRecord
	UnresolvedBatches []UnresolvedBatch
	Totals            DailyTotals
	Anomalies         []Anomaly
	TransFile         string
	CkscanFile        string
	SicomFile         string
}

type UnresolvedBatch struct {
	Lote    int
	Agencia int
	Fecha   string
	Total   decimal.Decimal
	Records []TransRecord
}

type OpenItem struct {
	ID          int64
	RunID       int64
	FechaOp     time.Time
	EntityID    string
	EntityType  string
	Monto       decimal.Decimal
	Codigo      string
	Descripcion string
	Resuelto    bool
	Nota        string
	CreatedAt   time.Time
}

type RunSummary struct {
	ID        int64
	FechaOp   time.Time
	FechaStr  string
	Totals    DailyTotals
	AnomalyCount int
	Brecha    decimal.Decimal
	CreatedAt time.Time
}
