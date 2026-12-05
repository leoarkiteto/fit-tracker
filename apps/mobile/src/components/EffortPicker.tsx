import React from "react";
import { View, Text, StyleSheet, TouchableOpacity, Modal } from "react-native";
import { Ionicons } from "@expo/vector-icons";

import { Button } from "./Button";
import { colors, spacing, borderRadius, typography } from "../theme";
import { ExerciseEffort } from "../types";

interface EffortPickerProps {
  visible: boolean;
  exerciseName: string;
  // Esforço já informado (ao reabrir o exercício); null = nenhum
  current: ExerciseEffort | null;
  // Escolha de um esforço, ou null para pular/limpar
  onSelect: (effort: ExerciseEffort | null) => void;
  // Fechar sem alterar (botão voltar do Android)
  onClose: () => void;
}

export const EFFORT_OPTIONS: {
  key: ExerciseEffort;
  label: string;
  hint: string;
  icon: keyof typeof Ionicons.glyphMap;
  color: string;
}[] = [
  {
    key: "easy",
    label: "Fácil",
    hint: "Sobrou força com essa carga",
    icon: "happy-outline",
    color: colors.success,
  },
  {
    key: "moderate",
    label: "Moderado",
    hint: "Carga na medida certa",
    icon: "thumbs-up-outline",
    color: colors.primary,
  },
  {
    key: "hard",
    label: "Difícil",
    hint: "Foi muito puxado",
    icon: "flame-outline",
    color: colors.warning,
  },
];

export const EffortPicker: React.FC<EffortPickerProps> = ({
  visible,
  exerciseName,
  current,
  onSelect,
  onClose,
}) => (
  <Modal
    visible={visible}
    transparent
    animationType="fade"
    onRequestClose={onClose}
  >
    <View style={styles.backdrop}>
      <View style={styles.card}>
        <Text style={styles.title}>Esforço do exercício</Text>
        <Text style={styles.subtitle}>
          Como foi a carga em {exerciseName}?
        </Text>

        <View style={styles.options}>
          {EFFORT_OPTIONS.map((option) => {
            const isSelected = current === option.key;
            return (
              <TouchableOpacity
                key={option.key}
                style={[
                  styles.option,
                  isSelected && {
                    borderColor: option.color,
                    backgroundColor: `${option.color}15`,
                  },
                ]}
                onPress={() => onSelect(option.key)}
                activeOpacity={0.7}
                accessibilityRole="radio"
                accessibilityState={{ selected: isSelected }}
              >
                <Ionicons
                  name={option.icon}
                  size={28}
                  color={isSelected ? option.color : colors.textLight}
                />
                <View style={styles.optionText}>
                  <Text style={styles.optionLabel}>{option.label}</Text>
                  <Text style={styles.optionHint}>{option.hint}</Text>
                </View>
                {isSelected && (
                  <Ionicons
                    name="checkmark-circle"
                    size={22}
                    color={option.color}
                  />
                )}
              </TouchableOpacity>
            );
          })}
        </View>

        <View style={styles.actions}>
          <Button
            title={current === null ? "Pular" : "Limpar"}
            variant="ghost"
            onPress={() => onSelect(null)}
          />
        </View>
      </View>
    </View>
  </Modal>
);

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: "rgba(0,0,0,0.5)",
    alignItems: "center",
    justifyContent: "center",
    padding: spacing.lg,
  },
  card: {
    alignSelf: "stretch",
    backgroundColor: colors.surface,
    borderRadius: borderRadius.xl,
    padding: spacing.lg,
    gap: spacing.md,
  },
  title: {
    fontSize: typography.xl,
    fontWeight: typography.bold,
    color: colors.textPrimary,
  },
  subtitle: {
    fontSize: typography.md,
    color: colors.textSecondary,
  },
  options: {
    gap: spacing.sm,
  },
  option: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
    padding: spacing.md,
    borderRadius: borderRadius.lg,
    borderWidth: 2,
    borderColor: colors.border,
    backgroundColor: colors.surface,
  },
  optionText: {
    flex: 1,
  },
  optionLabel: {
    fontSize: typography.lg,
    fontWeight: typography.semibold,
    color: colors.textPrimary,
  },
  optionHint: {
    fontSize: typography.sm,
    color: colors.textSecondary,
  },
  actions: {
    flexDirection: "row",
    justifyContent: "flex-end",
    gap: spacing.sm,
    marginTop: spacing.sm,
  },
});
