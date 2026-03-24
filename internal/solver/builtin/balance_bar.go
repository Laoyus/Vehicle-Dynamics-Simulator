package builtin

import (
	"fmt"
	"math"

	"github.com/yourusername/fsae-dynamics/internal/solver"
)

// BalanceBarSolver computes the balance bar position required to achieve a
// desired front/rear brake bias, and reports resulting line pressures and
// MC force split.
//
// Physics model:
//   The balance bar (bias bar) sits between the brake pedal and two master
//   cylinders. Its pivot position α (0.0 = fully rear, 1.0 = fully front)
//   splits pedal force linearly:
//
//     F_front = α  * F_pedal
//     F_rear  = (1-α) * F_pedal
//
//   Line pressure from each MC:
//     P_front = F_front / A_MC_front
//     P_rear  = F_rear  / A_MC_rear
//
//   Bias is defined here as the front pressure fraction:
//     B = P_front / (P_front + P_rear)
//
//   Solving for α given desired B:
//     α = B * A_front / (A_rear + B * (A_front - A_rear))
//
// All area calculations use the correct π/4 * d² formula.
type BalanceBarSolver struct{}

func NewBalanceBarSolver() *BalanceBarSolver { return &BalanceBarSolver{} }

func (b *BalanceBarSolver) ID() string   { return "balance_bar" }
func (b *BalanceBarSolver) Name() string { return "Balance Bar Calculator" }
func (b *BalanceBarSolver) Description() string {
	return "Computes balance bar position for a desired front/rear brake bias, " +
		"and reports MC force split and resulting line pressures for both circuits."
}

func (b *BalanceBarSolver) InputSchema() map[string]solver.FieldSchema {
	minZero := 0.0
	min1 := 1.0
	max99 := 99.0
	return map[string]solver.FieldSchema{
		"pedal_force": {
			Type:        "number",
			Label:       "Pedal Force",
			Unit:        "N",
			Description: "Total force applied at the brake pedal",
			Default:     500.0,
			Min:         &minZero,
			Required:    true,
		},
		"mc_bore_front": {
			Type:        "number",
			Label:       "Front Master Cylinder Bore",
			Unit:        "mm",
			Description: "Bore diameter of the front MC (Wilwood 5/8\" = 15.875 mm)",
			Default:     15.875,
			Min:         &minZero,
			Required:    true,
		},
		"mc_bore_rear": {
			Type:        "number",
			Label:       "Rear Master Cylinder Bore",
			Unit:        "mm",
			Description: "Bore diameter of the rear MC",
			Default:     15.875,
			Min:         &minZero,
			Required:    true,
		},
		"desired_bias_pct": {
			Type:        "number",
			Label:       "Desired Front Brake Bias",
			Unit:        "%",
			Description: "Target front circuit pressure as a percentage of total (e.g. 60 means 60% front)",
			Default:     60.0,
			Min:         &min1,
			Max:         &max99,
			Required:    true,
		},
	}
}

func (b *BalanceBarSolver) Solve(input solver.SolveInput) (solver.SolveOutput, error) {
	out := solver.SolveOutput{
		Results:  make(map[string]interface{}),
		Metadata: map[string]string{"solver": "balance_bar", "units": "N, mm, MPa"},
	}

	get := func(key string) (float64, error) {
		v, ok := input.Parameters[key]
		if !ok {
			return 0, fmt.Errorf("missing parameter: %s", key)
		}
		switch t := v.(type) {
		case float64:
			return t, nil
		case int:
			return float64(t), nil
		case int64:
			return float64(t), nil
		default:
			return 0, fmt.Errorf("parameter %s must be numeric", key)
		}
	}

	fPedal, err := get("pedal_force")
	if err != nil {
		return out, err
	}
	dFront, err := get("mc_bore_front")
	if err != nil {
		return out, err
	}
	dRear, err := get("mc_bore_rear")
	if err != nil {
		return out, err
	}
	biasDesired, err := get("desired_bias_pct")
	if err != nil {
		return out, err
	}

	// MC piston areas (mm²) — correct formula: π/4 * d²
	aFront := math.Pi / 4.0 * dFront * dFront
	aRear  := math.Pi / 4.0 * dRear  * dRear

	B := biasDesired / 100.0 // fraction

	// Solve for balance bar position α
	// α = B * A_front / (A_rear + B * (A_front - A_rear))
	denom := aRear + B*(aFront-aRear)
	if math.Abs(denom) < 1e-12 {
		return out, fmt.Errorf("degenerate inputs: denominator approaches zero")
	}
	alpha := B * aFront / denom // 0.0 = all rear, 1.0 = all front

	// Clamp to physical range and warn if outside
	if alpha < 0.0 || alpha > 1.0 {
		out.Warnings = append(out.Warnings,
			fmt.Sprintf("desired bias %.1f%% is not achievable with these MC bores — α=%.3f is out of range [0,1]", biasDesired, alpha))
		alpha = math.Max(0.0, math.Min(1.0, alpha))
	}

	// Force split
	fFront := alpha * fPedal
	fRear  := (1.0 - alpha) * fPedal

	// Line pressures (N/mm² = MPa)
	pFront := fFront / aFront
	pRear  := fRear  / aRear

	// Achieved bias (confirm round-trip)
	achievedBias := pFront / (pFront + pRear) * 100.0

	// Balance bar offset from centre
	// Convention: 0% = centred, +% = shifted toward front, -% = shifted toward rear
	offsetPct := (alpha - 0.5) * 100.0

	// Warn on extreme positions
	if math.Abs(offsetPct) > 40.0 {
		out.Warnings = append(out.Warnings,
			fmt.Sprintf("balance bar is %.1f%% off-centre — consider different MC bore sizes", offsetPct))
	}

	r := func(v float64, decimals int) float64 {
		p := math.Pow(10, float64(decimals))
		return math.Round(v*p) / p
	}

	out.Results = map[string]interface{}{
		// Balance bar
		"balance_bar_position_pct":  r(alpha*100.0, 2),   // 0=all rear, 100=all front
		"balance_bar_offset_pct":    r(offsetPct, 2),     // signed offset from centre

		// MC force split
		"mc_force_front_N":          r(fFront, 2),
		"mc_force_rear_N":           r(fRear, 2),

		// Line pressures
		"line_pressure_front_MPa":   r(pFront, 4),
		"line_pressure_rear_MPa":    r(pRear, 4),

		// Verification
		"achieved_bias_pct":         r(achievedBias, 2),
		"mc_area_front_mm2":         r(aFront, 4),
		"mc_area_rear_mm2":          r(aRear, 4),
	}

	return out, nil
}
