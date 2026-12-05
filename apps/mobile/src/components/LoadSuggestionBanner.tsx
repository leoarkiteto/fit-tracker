import React from "react";
import {
  View,
  Text,
  StyleSheet,
  TouchableOpacity,
  ActivityIndicator,
} from "react-native";

import { colors, spacing, borderRadius, typography } from "../theme";
import { LoadSuggestion } from "../types";
import { formatSuggestedWeight, getSuggestionReason } from "../utils";

interface LoadSuggestionBannerProps {
  suggestion: LoadSuggestion;
  busy?: boolean;
  onAccept: () => void;
  onReject: () => void;
}

export const LoadSuggestionBanner: React.FC<LoadSuggestionBannerProps> = ({
  suggestion,
  busy = false,
  onAccept,
  onReject,
}) => {
  const tint = suggestion.direction === "up" ? colors.success : colors.warning;

  return (
    <View
      style={[
        styles.container,
        { borderColor: tint, backgroundColor: `${tint}15` },
      ]}
    >
      <Text style={styles.label}>Sugestão de carga</Text>
      <Text style={[styles.weight, { color: tint }]}>
        {formatSuggestedWeight(suggestion)}
      </Text>
      <Text style={styles.reason}>{getSuggestionReason(suggestion)}</Text>

      <View style={styles.actions}>
        <TouchableOpacity
          style={[styles.rejectButton, busy && styles.disabled]}
          onPress={onReject}
          disabled={busy}
          accessibilityRole="button"
          accessibilityLabel="Recusar sugestão de carga"
        >
          <Text style={styles.rejectText}>Recusar</Text>
        </TouchableOpacity>
        <TouchableOpacity
          style={[
            styles.acceptButton,
            { backgroundColor: tint },
            busy && styles.disabled,
          ]}
          onPress={onAccept}
          disabled={busy}
          accessibilityRole="button"
          accessibilityLabel="Aceitar sugestão de carga"
        >
          {busy ? (
            <ActivityIndicator size="small" color={colors.white} />
          ) : (
            <Text style={styles.acceptText}>Aceitar</Text>
          )}
        </TouchableOpacity>
      </View>
    </View>
  );
};

const styles = StyleSheet.create({
  container: {
    marginTop: spacing.md,
    padding: spacing.md,
    borderRadius: borderRadius.md,
    borderWidth: 1,
  },
  label: {
    fontSize: typography.xs,
    color: colors.textSecondary,
    fontWeight: typography.semibold,
  },
  weight: {
    fontSize: typography.xl,
    fontWeight: typography.bold,
    marginTop: spacing.xs,
  },
  reason: {
    fontSize: typography.sm,
    color: colors.textSecondary,
    marginTop: spacing.xs,
  },
  actions: {
    flexDirection: "row",
    justifyContent: "flex-end",
    gap: spacing.sm,
    marginTop: spacing.md,
  },
  rejectButton: {
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
    borderRadius: borderRadius.sm,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    alignItems: "center",
    justifyContent: "center",
  },
  rejectText: {
    fontSize: typography.sm,
    fontWeight: typography.semibold,
    color: colors.textSecondary,
  },
  acceptButton: {
    minWidth: 88,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
    borderRadius: borderRadius.sm,
    alignItems: "center",
    justifyContent: "center",
  },
  acceptText: {
    fontSize: typography.sm,
    fontWeight: typography.semibold,
    color: colors.white,
  },
  disabled: {
    opacity: 0.6,
  },
});
