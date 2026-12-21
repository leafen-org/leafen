package v3

import (
	"encoding/json"

	"leafen.org/leafen/internal/drive/signing"
)

// A PDF's places to sign and what each signer signed with are kept as JSON
// (signature_places, signature_signers) and answered as they are kept:
// field by field in their records' order, which written leaves to them.

func (places signaturePlacesWire) MarshalJSON() ([]byte, error) {
	type kept signaturePlacesWire
	return json.Marshal(kept(places))
}

func (signed signatureSignedWire) MarshalJSON() ([]byte, error) {
	type kept signatureSignedWire
	return json.Marshal(kept(signed))
}

// places are the places a request asks to sign, as they are kept.
func (wanted *signatureAskWire) places() *signaturePlacesWire {
	return &signaturePlacesWire{Signers: wanted.Signers, Fields: wanted.Fields}
}

// strokesOf is a drawn signature's lines as the signed PDF draws them.
func strokesOf(strokes [][][2]float64) [][]signing.Point {
	if strokes == nil {
		return nil
	}
	drawn := make([][]signing.Point, len(strokes))
	for at, stroke := range strokes {
		drawn[at] = make([]signing.Point, len(stroke))
		for spot, point := range stroke {
			drawn[at][spot] = signing.Point(point)
		}
	}
	return drawn
}
