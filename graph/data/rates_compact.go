// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package data

import (
	"io"

	"github.com/Lexer747/acci-ping/utils/errors"
)

func (r *Rates) AsCompact(w io.Writer) error {
	ret := make([]byte, r.byteLen())
	_ = r.write(ret)
	_, err := w.Write(ret)
	return err
}

func (r *Rates) FromCompact(input []byte) (int, error) {
	header, data := r.twoPhaseRead()
	ratesLen := 0
	i, err := header(input, &ratesLen)
	if err != nil {
		return i, err
	}
	return i + data(input[i:], ratesLen), nil
}

func (r *Rates) write(ret []byte) int {
	header, data := r.twoPhaseWrite()
	i := header(ret)
	i += data(ret[i:])
	return i
}

func (r *Rates) twoPhaseWrite() (phasedWrite, phasedWrite) {
	return func(ret []byte) int {
			i := writeByte(ret, RatesID)
			i += writeLen(ret[i:], *r)
			return i
		}, func(ret []byte) int {
			i := 0
			for _, c := range *r {
				i += writeRateChange(ret[i:], c)
			}
			return i
		}
}

func (r *Rates) twoPhaseRead() (
	func(input []byte, ratesLen *int) (int, error),
	func(input []byte, ratesLen int) int,
) {
	return func(input []byte, ratesLen *int) (int, error) {
			i, err := readID(input, RatesID)
			if err != nil {
				return i, errors.Wrap(err, "while reading compact Rates")
			}
			i += readLen(input[i:], ratesLen)
			return i, nil
		},
		func(input []byte, ratesLen int) int {
			*r = make(Rates, ratesLen)
			i := 0
			for index := range *r {
				i += readRateChange(input[i:], &(*r)[index])
			}
			return i
		}
}

func (r *Rates) byteLen() int {
	return idLen + sliceLenFixed(*r, rateChangeLen)
}

func writeRateChange(b []byte, c RateChange) int {
	i := writeInt64(b, c.Index)
	i += writeDuration(b[i:], c.Period)
	i += writeByte(b[i:], c.Event)
	return i
}

func readRateChange(b []byte, c *RateChange) int {
	i := readInt64(b, &c.Index)
	i += readDuration(b[i:], &c.Period)
	i += readByte(b[i:], &c.Event)
	return i
}
