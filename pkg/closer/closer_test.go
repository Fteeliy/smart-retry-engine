package closer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/Fteeliy/smart-retry-engine/pkg/closer"
)

type CloserSuite struct {
	suite.Suite
}

func TestCloserSuite(t *testing.T) {
	suite.Run(t, new(CloserSuite))
}

func (s *CloserSuite) TestLIFOOrder() {
	c := closer.New()
	var order []string
	for _, name := range []string{"first", "second", "third"} {
		name := name
		c.AddNamed(name, func(_ context.Context) error {
			order = append(order, name)
			return nil
		})
	}
	s.NoError(c.CloseAll(context.Background()))
	s.Equal([]string{"third", "second", "first"}, order)
}

func (s *CloserSuite) TestAllClosersRunEvenIfOneFails() {
	c := closer.New()
	var ran []string
	c.AddNamed("a", func(_ context.Context) error {
		ran = append(ran, "a")
		return nil
	})
	c.AddNamed("b", func(_ context.Context) error {
		ran = append(ran, "b")
		return errors.New("b failed")
	})
	c.AddNamed("c", func(_ context.Context) error {
		ran = append(ran, "c")
		return nil
	})
	err := c.CloseAll(context.Background())
	s.Error(err)
	s.Contains(err.Error(), "b failed")
	// LIFO: c ran, b ran (with error), a ran — all three executed.
	s.Equal([]string{"c", "b", "a"}, ran)
}

func (s *CloserSuite) TestEmpty_ReturnsNil() {
	c := closer.New()
	s.NoError(c.CloseAll(context.Background()))
}

func (s *CloserSuite) TestMultipleErrors_AllReportedInResult() {
	c := closer.New()
	c.AddNamed("x", func(_ context.Context) error { return errors.New("err-x") })
	c.AddNamed("y", func(_ context.Context) error { return errors.New("err-y") })
	err := c.CloseAll(context.Background())
	s.Error(err)
	s.Contains(err.Error(), "err-x")
	s.Contains(err.Error(), "err-y")
}
