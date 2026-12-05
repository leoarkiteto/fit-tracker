import React from "react";
import { View, Text, StyleSheet } from "react-native";
import { Ionicons } from "@expo/vector-icons";
import { useNavigation } from "@react-navigation/native";
import { NativeStackNavigationProp } from "@react-navigation/native-stack";

import { useApp } from "../context/AppContext";
import { Card } from "./Card";
import { colors, spacing, typography } from "../theme";
import { RootStackParamList } from "../navigation/types";
import { WorkoutFeedback } from "../types";
import { formatDate, formatDuration, getFeedbackLabel } from "../utils";

const MAX_EXECUTIONS = 5;

const FEEDBACK_COLORS: Record<WorkoutFeedback, string> = {
  light: colors.success,
  ok: colors.primary,
  heavy: colors.error,
};

interface RecentExecutionsProps {
  workoutId: string;
}

export const RecentExecutions: React.FC<RecentExecutionsProps> = ({
  workoutId,
}) => {
  const navigation =
    useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { completedWorkouts } = useApp();

  const executions = completedWorkouts
    .filter((cw) => cw.workoutId === workoutId)
    .sort(
      (a, b) =>
        new Date(b.completedAt).getTime() - new Date(a.completedAt).getTime()
    )
    .slice(0, MAX_EXECUTIONS);

  return (
    <View style={styles.section}>
      <Text style={styles.sectionTitle}>Últimas execuções</Text>
      {executions.length === 0 ? (
        <Text style={styles.emptyText}>
          Nenhuma execução registrada deste treino ainda.
        </Text>
      ) : (
        executions.map((execution) => (
          <Card
            key={execution.id}
            style={styles.row}
            onPress={() =>
              navigation.navigate("ExecutionDetail", {
                executionId: execution.id,
              })
            }
          >
            <View style={styles.rowInfo}>
              <Text style={styles.rowDate}>
                {formatDate(execution.completedAt)}
              </Text>
              <View style={styles.rowMeta}>
                <Ionicons
                  name="time-outline"
                  size={14}
                  color={colors.textSecondary}
                />
                <Text style={styles.rowMetaText}>
                  {formatDuration(execution.durationSeconds)}
                </Text>
                <Text style={styles.rowMetaText}>•</Text>
                <Text
                  style={[
                    styles.rowMetaText,
                    execution.feedback
                      ? {
                          color: FEEDBACK_COLORS[execution.feedback],
                          fontWeight: typography.semibold,
                        }
                      : styles.noFeedback,
                  ]}
                >
                  {getFeedbackLabel(execution.feedback)}
                </Text>
              </View>
            </View>
            <Ionicons
              name="chevron-forward"
              size={20}
              color={colors.textLight}
            />
          </Card>
        ))
      )}
    </View>
  );
};

const styles = StyleSheet.create({
  section: {
    paddingHorizontal: spacing.lg,
    marginTop: spacing.lg,
  },
  sectionTitle: {
    fontSize: typography.lg,
    fontWeight: typography.bold,
    color: colors.textPrimary,
    marginBottom: spacing.md,
  },
  emptyText: {
    fontSize: typography.sm,
    color: colors.textSecondary,
  },
  row: {
    flexDirection: "row",
    alignItems: "center",
    marginBottom: spacing.sm,
  },
  rowInfo: {
    flex: 1,
  },
  rowDate: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.textPrimary,
  },
  rowMeta: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.xs,
    marginTop: spacing.xs,
  },
  rowMetaText: {
    fontSize: typography.sm,
    color: colors.textSecondary,
  },
  noFeedback: {
    fontStyle: "italic",
    color: colors.textLight,
  },
});
