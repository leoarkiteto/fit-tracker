import React, { useEffect, useState } from "react";
import { View, Text, StyleSheet, TouchableOpacity, Modal } from "react-native";
import { Ionicons } from "@expo/vector-icons";

import { Button } from "./Button";
import { colors, spacing, borderRadius, typography } from "../theme";
import { WorkoutFeedback } from "../types";

interface FeedbackModalProps {
  visible: boolean;
  // Enviando o treino: bloqueia as ações e mostra o estado de carregamento
  loading?: boolean;
  onConfirm: (feedback: WorkoutFeedback) => void;
  // Volta para a sessão sem finalizar
  onCancel: () => void;
}

const OPTIONS: {
  key: WorkoutFeedback;
  label: string;
  hint: string;
  icon: keyof typeof Ionicons.glyphMap;
  color: string;
}[] = [
  {
    key: "light",
    label: "Leve",
    hint: "Poderia ter feito mais",
    icon: "happy-outline",
    color: colors.success,
  },
  {
    key: "ok",
    label: "Ok",
    hint: "Na medida certa",
    icon: "thumbs-up-outline",
    color: colors.primary,
  },
  {
    key: "heavy",
    label: "Pesado",
    hint: "Foi puxado",
    icon: "flame-outline",
    color: colors.warning,
  },
];

export const FeedbackModal: React.FC<FeedbackModalProps> = ({
  visible,
  loading = false,
  onConfirm,
  onCancel,
}) => {
  const [selected, setSelected] = useState<WorkoutFeedback | null>(null);

  // Cada abertura começa sem escolha
  useEffect(() => {
    if (visible) setSelected(null);
  }, [visible]);

  return (
    <Modal
      visible={visible}
      transparent
      animationType="fade"
      onRequestClose={() => {
        if (!loading) onCancel();
      }}
    >
      <View style={styles.backdrop}>
        <View style={styles.card}>
          <Text style={styles.title}>Como foi o treino?</Text>
          <Text style={styles.subtitle}>
            Escolha uma opção para finalizar.
          </Text>

          <View style={styles.options}>
            {OPTIONS.map((option) => {
              const isSelected = selected === option.key;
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
                  onPress={() => setSelected(option.key)}
                  disabled={loading}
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
              title="Voltar"
              variant="ghost"
              onPress={onCancel}
              disabled={loading}
            />
            <Button
              title="Finalizar treino"
              onPress={() => {
                if (selected) onConfirm(selected);
              }}
              disabled={selected === null}
              loading={loading}
            />
          </View>
        </View>
      </View>
    </Modal>
  );
};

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
