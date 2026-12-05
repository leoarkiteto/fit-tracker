import React from "react";
import { View, Text, StyleSheet } from "react-native";
import { Ionicons } from "@expo/vector-icons";

import { colors, spacing, typography } from "../theme";
import { LoadSuggestion } from "../types";
import { formatLoadChange, formatWeightKg } from "../utils";

interface LoadChangeIndicatorProps {
  suggestion: Pick<
    LoadSuggestion,
    "direction" | "suggestedWeight" | "previousWeight"
  >;
  // Cores mais claras para fundos escuros
  light?: boolean;
}

export const LoadChangeIndicator: React.FC<LoadChangeIndicatorProps> = ({
  suggestion,
  light = false,
}) => {
  const up = suggestion.direction === "up";
  const color = up ? colors.success : colors.warning;
  const amount = formatWeightKg(
    Math.abs(suggestion.suggestedWeight - suggestion.previousWeight)
  );

  return (
    <View
      style={[styles.container, light && styles.containerLight]}
      accessible
      accessibilityLabel={`Carga ${up ? "aumentada" : "reduzida"} em ${amount} pela progressão`}
    >
      <Ionicons name={up ? "arrow-up" : "arrow-down"} size={14} color={color} />
      <Text style={[styles.text, { color }]}>
        {formatLoadChange(suggestion)}
      </Text>
    </View>
  );
};

const styles = StyleSheet.create({
  container: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.xs,
  },
  // Fundo claro para manter o contraste sobre fundos escuros
  containerLight: {
    alignSelf: "center",
    backgroundColor: colors.white,
    paddingHorizontal: spacing.sm,
    paddingVertical: spacing.xs,
    borderRadius: 999,
  },
  text: {
    fontSize: typography.sm,
    fontWeight: typography.semibold,
  },
});
