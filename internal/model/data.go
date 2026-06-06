package model

import "time"

type DataSource string

const (
	SourceTrans  DataSource = "trans"
	SourceCkscan DataSource = "ckscan"
	SourceSicom  DataSource = "sicom"
)

type OperationalDay struct {
	FechaOp     string    `json:"fecha_op"`
	Nota        string    `json:"nota,omitempty"`
	TransRows   int       `json:"trans_rows"`
	CkscanRows  int       `json:"ckscan_rows"`
	SicomRows   int       `json:"sicom_rows"`
	TransFile   string    `json:"trans_file,omitempty"`
	CkscanFile  string    `json:"ckscan_file,omitempty"`
	SicomFile   string    `json:"sicom_file,omitempty"`
	Complete    bool      `json:"complete"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type MergedStagingSources struct {
	Trans        []TransRecord  `json:"-"`
	Ckscan       []CkscanRecord `json:"-"`
	Sicom        []SicomRecord  `json:"-"`
	DaysIncluded []string       `json:"days_included"`
	DaysSkipped  []string       `json:"days_skipped"`
	TransRows    int            `json:"trans_rows"`
	CkscanRows   int            `json:"ckscan_rows"`
	SicomRows    int            `json:"sicom_rows"`
}

type StoredTransRow struct {
	FechaOp        string `json:"fecha_op"`
	RowNum         int    `json:"row_num"`
	Lote           int    `json:"lote"`
	Agencia        int    `json:"agencia"`
	CuentaContable string `json:"cuenta_contable"`
	CuentaCliente  int64  `json:"cuenta_cliente"`
	CodTrans       string `json:"cod_trans"`
	Descripcion    string `json:"descripcion"`
	Monto          string `json:"monto"`
	TipoMov        int    `json:"tipo_mov"`
	NumCheque      int64  `json:"num_cheque"`
}

type StoredCkscanRow struct {
	FechaOp        string `json:"fecha_op"`
	RowNum         int    `json:"row_num"`
	CuentaReceptor string `json:"cuenta_receptor"`
	NumCheque      int64  `json:"num_cheque"`
	Monto          string `json:"monto"`
	Estado         string `json:"estado"`
	BIC            string `json:"bic"`
	NIU            int64  `json:"niu"`
	Banco          int    `json:"banco"`
}

type StoredSicomRow struct {
	FechaOp        string `json:"fecha_op"`
	RowNum         int    `json:"row_num"`
	Secuencia      int64  `json:"secuencia"`
	CuentaReceptor string `json:"cuenta_receptor"`
	Receptor       string `json:"receptor"`
	Monto          string `json:"monto"`
	Estado         string `json:"estado"`
	FechaEfectiva  string `json:"fecha_efectiva"`
}

type StoredRecordQuery struct {
	Source DataSource
	Fecha  string
	From   string
	To     string
	Q      string
	Limit  int
	Offset int
}

type StoredRecordsResult struct {
	Source DataSource `json:"source"`
	Total  int        `json:"total"`
	Limit  int        `json:"limit"`
	Offset int        `json:"offset"`
	Rows   any        `json:"rows"`
}
