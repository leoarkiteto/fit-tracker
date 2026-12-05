import { LoadSuggestion } from "../types";

// Peso no formato brasileiro: 12,5 kg (até 2 casas, sem zeros à direita)
export const formatWeightKg = (weight: number): string => {
  const rounded = Math.round(weight * 100) / 100;
  return `${String(rounded).replace(".", ",")} kg`;
};

export const getSuggestionArrow = (
  direction: LoadSuggestion["direction"]
): string => (direction === "up" ? "↑" : "↓");

// "12,5 kg ↑"
export const formatSuggestedWeight = (
  suggestion: Pick<LoadSuggestion, "suggestedWeight" | "direction">
): string =>
  `${formatWeightKg(suggestion.suggestedWeight)} ${getSuggestionArrow(
    suggestion.direction
  )}`;

// Variação assinada da carga: "+2,5 kg" / "-2,5 kg"
export const formatLoadChange = (
  suggestion: Pick<LoadSuggestion, "suggestedWeight" | "previousWeight">
): string => {
  const delta = suggestion.suggestedWeight - suggestion.previousWeight;
  const sign = delta < 0 ? "-" : "+";
  return `${sign}${formatWeightKg(Math.abs(delta))}`;
};

// Motivo da Sugestão de carga, em português
export const getSuggestionReason = (
  suggestion: Pick<LoadSuggestion, "reason" | "plannedSets" | "plannedReps">
): string => {
  const plan = `${suggestion.plannedSets}×${suggestion.plannedReps}`;
  switch (suggestion.reason) {
    case "easy_met":
      return `Você achou fácil e cumpriu ${plan}`;
    case "moderate_met_twice":
      return `Você achou moderado e cumpriu ${plan} duas vezes seguidas`;
    case "hard_not_met":
      return "Você achou difícil e não completou as séries";
    default:
      return "";
  }
};
