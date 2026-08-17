package list

import (
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
)

// RenderTable writes the 7-column docker-style table (D-07/D-08):
// NAME STATUS ACTIVE VERSION IMAGE SIZE CREATED; ACTIVE is "*" when the row
// is active, empty otherwise. tabwriter padding matches docker context ls.
// Output ends with a blank line so the shell prompt is not glued to the table.
func RenderTable(w io.Writer, rows []Row) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSTATUS\tACTIVE\tVERSION\tIMAGE\tSIZE\tCREATED")
	for _, r := range rows {
		active := ""
		if r.Active {
			active = "*"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Name, r.Status, active, r.Version, r.Image, r.Size, r.Created)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// jsonRow is the wire shape for RenderJSON: stable D-09 field names, active
// as bool, size and created as strings (A2 — created is RFC3339, formatted by
// the caller).
type jsonRow struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Active  bool   `json:"active"`
	Version string `json:"version"`
	Image   string `json:"image"`
	Size    string `json:"size"`
	Created string `json:"created"`
}

// RenderJSON writes rows as a JSON array of objects (D-09). Zero rows render
// as [] (the slice is non-nil, so encoding/json never emits null). Output is
// pretty-printed (2-space indent) and ends with a blank line so the shell
// prompt is not glued to the JSON block.
func RenderJSON(w io.Writer, rows []Row) error {
	out := make([]jsonRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, jsonRow{
			Name:    r.Name,
			Status:  r.Status,
			Active:  r.Active,
			Version: r.Version,
			Image:   r.Image,
			Size:    r.Size,
			Created: r.Created,
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// RenderQuiet writes one environment name per line (docker -q convention).
func RenderQuiet(w io.Writer, rows []Row) error {
	for _, r := range rows {
		if _, err := fmt.Fprintln(w, r.Name); err != nil {
			return err
		}
	}
	return nil
}
