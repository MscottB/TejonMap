package reports

import (
	"fmt"
	"strconv"
	"strings"
)

func csvCell(raw string) string {
	safe := raw
	if len(safe) > 0 {
		switch safe[0] {
		case '=', '+', '-', '@', '\t', '\r':
			safe = "'" + safe
		}
	}
	if strings.ContainsAny(safe, "\",\r\n") {
		return `"` + strings.ReplaceAll(safe, `"`, `""`) + `"`
	}
	return safe
}

func writeCSVRow(b *strings.Builder, cols []string) {
	b.WriteString(strings.Join(cols, ","))
	b.WriteString("\r\n")
}

func renderCSV(req ReportRequest, data ReportData) string {
	en := isEnglish(req.Branding.Locale)
	var b strings.Builder
	b.WriteString("\xef\xbb\xbf") // UTF-8 BOM for clean Excel accents.

	switch req.Branding.CSVTarget {
	case CSVTargetTopTables:
		writeCSVRow(&b, []string{"Server", "Database", "Schema", "Object", "Type", "Rows_Estimate", "Total_MB", "Data_MB", "Index_MB", "LOB_TOAST_MB", "Free_MB", "Heavy_Columns", "Heavy_Column_Names", "PG_Max_Col_Est_MB"})
		for _, r := range data.TopTables {
			writeCSVRow(&b, []string{
				csvCell(r.ServerName),
				csvCell(r.DatabaseName),
				csvCell(r.SchemaName),
				csvCell(r.ObjectName),
				csvCell(r.ObjectType),
				strconv.FormatInt(r.RowEstimate, 10),
				fmt.Sprintf("%.4f", r.TotalMB),
				fmt.Sprintf("%.4f", r.DataMB),
				fmt.Sprintf("%.4f", r.IndexMB),
				fmt.Sprintf("%.4f", r.LobMB),
				fmt.Sprintf("%.4f", r.FreeMB),
				strconv.Itoa(r.HeavyColumns),
				csvCell(r.HeavyColNames),
				fmt.Sprintf("%.4f", r.MaxPGColEstMB),
			})
		}
	case CSVTargetCleanup:
		writeCSVRow(&b, []string{"Server", "Database", "Status", "Reason", "Inbound_Refs", "Size_MB", "Free_MB", "Excess_Log_MB", "Reclaimable_MB", "Applications", "Last_Activity_At", "Days_Inactive", "Observation_Since"})
		for _, r := range data.Cleanup {
			days := ""
			if r.DaysSinceActivity >= 0 {
				days = strconv.Itoa(r.DaysSinceActivity)
			}
			writeCSVRow(&b, []string{
				csvCell(r.ServerName),
				csvCell(r.DatabaseName),
				csvCell(statusLabel(r.Status, en)),
				csvCell(r.Reason),
				strconv.Itoa(r.InboundRefs),
				fmt.Sprintf("%.4f", r.SizeMB),
				fmt.Sprintf("%.4f", r.FreeMB),
				fmt.Sprintf("%.4f", r.ExcessLogMB),
				fmt.Sprintf("%.4f", r.ReclaimableMB),
				csvCell(r.Applications),
				csvCell(r.LastActivityAt),
				days,
				csvCell(r.ObservationSince),
			})
		}
	case CSVTargetBlockers:
		writeCSVRow(&b, []string{"Severity", "Category", "Server", "Database", "Item", "Detail", "Size_MB"})
		for _, r := range data.Blockers {
			writeCSVRow(&b, []string{
				csvCell(strings.ToUpper(r.Severity)),
				csvCell(r.Category),
				csvCell(r.ServerName),
				csvCell(r.DatabaseName),
				csvCell(r.ItemName),
				csvCell(r.Detail),
				fmt.Sprintf("%.4f", r.SizeMB),
			})
		}
	case CSVTargetDependencies:
		writeCSVRow(&b, []string{"Kind", "Source_Server", "Source_Database", "Source_Item", "Target_Server", "Target_Database", "Target_Detail"})
		for _, r := range data.Dependencies {
			writeCSVRow(&b, []string{
				csvCell(r.Kind),
				csvCell(r.SourceServer),
				csvCell(r.SourceDB),
				csvCell(r.SourceItem),
				csvCell(r.TargetServer),
				csvCell(r.TargetDB),
				csvCell(r.TargetDetail),
			})
		}
	case CSVTargetAccounts:
		writeCSVRow(&b, []string{"Server", "Database", "Principal", "Type", "Privileged", "Disabled", "Grants", "Denies", "Custodian"})
		for _, r := range data.Accounts {
			writeCSVRow(&b, []string{
				csvCell(r.ServerName),
				csvCell(r.DatabaseName),
				csvCell(r.PrincipalName),
				csvCell(r.PrincipalType),
				strconv.FormatBool(r.IsPrivileged),
				strconv.FormatBool(r.IsDisabled),
				strconv.Itoa(r.GrantCount),
				strconv.Itoa(r.DenyCount),
				csvCell(r.Custodian),
			})
		}
	case CSVTargetAccessRisks:
		writeCSVRow(&b, []string{"Severity", "Risk_Code", "Server", "Database", "Principal", "Type", "Detail", "Grants", "Denies", "Custodian"})
		for _, r := range data.AccessRisks {
			writeCSVRow(&b, []string{
				csvCell(strings.ToUpper(r.Severity)),
				csvCell(r.RiskCode),
				csvCell(r.ServerName),
				csvCell(r.DatabaseName),
				csvCell(r.PrincipalName),
				csvCell(r.PrincipalType),
				csvCell(r.Detail),
				strconv.Itoa(r.GrantCount),
				strconv.Itoa(r.DenyCount),
				csvCell(r.Custodian),
			})
		}
	case CSVTargetFailingJobs:
		writeCSVRow(&b, []string{"Server", "Job", "Enabled", "Runs", "Failures", "Fail_Rate_Pct", "Last_Run_At", "Last_Failed_At", "Last_Status", "Last_Error"})
		for _, r := range data.FailingJobs {
			writeCSVRow(&b, []string{
				csvCell(r.ServerName),
				csvCell(r.JobName),
				strconv.FormatBool(r.Enabled),
				strconv.FormatInt(r.RunCount, 10),
				strconv.FormatInt(r.FailCount, 10),
				strconv.Itoa(r.FailRatePct),
				csvCell(r.LastRunAt),
				csvCell(r.LastFailedAt),
				csvCell(r.LastStatus),
				csvCell(r.LastError),
			})
		}
	default:
		header := make([]string, 0, len(req.Sections.InventoryColumns))
		for _, col := range req.Sections.InventoryColumns {
			if col == "size_total" {
				header = append(header, "Size_MB")
				continue
			}
			header = append(header, csvCell(inventoryColLabel(col, en)))
		}
		writeCSVRow(&b, header)
		for _, row := range data.Databases {
			vals := make([]string, 0, len(req.Sections.InventoryColumns))
			for _, col := range req.Sections.InventoryColumns {
				switch col {
				case "server_port":
					if row.ServerPort > 0 {
						vals = append(vals, strconv.Itoa(row.ServerPort))
					} else {
						vals = append(vals, "")
					}
				case "size_total":
					vals = append(vals, fmt.Sprintf("%.4f", row.SizeMB))
				case "objects_count":
					vals = append(vals, strconv.Itoa(row.ObjectsCount))
				case "routines_count":
					vals = append(vals, strconv.Itoa(row.RoutinesCount))
				case "days_inactive":
					if row.DaysSinceActivity >= 0 {
						vals = append(vals, strconv.Itoa(row.DaysSinceActivity))
					} else {
						vals = append(vals, "")
					}
				case "sessions":
					vals = append(vals, strconv.Itoa(row.ActiveSessions))
				default:
					vals = append(vals, csvCell(inventoryColValue(row, col, en)))
				}
			}
			writeCSVRow(&b, vals)
		}
	}
	return b.String()
}
